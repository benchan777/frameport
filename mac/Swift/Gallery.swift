import SwiftUI

struct Preview {
    let name: String
    let photo: Bool
    let image: NSImage?
    init(_ v: Value) {
        name = v["name"].string
        photo = v["photo"].flag
        image = Data(base64Encoded: v["image"].string).flatMap { NSImage(data: $0) }
    }
}

extension Session {
    var count: Int { summary["count"].int }
    var pages: Int { max(1, (count + 23) / 24) }
    var visible: Range<Int> { min(count,page*24)..<min(count,page*24+24) }
    var dates: [String:Int] {
        observed.merging(summary["dates"].raw as? [String:Int] ?? [:]) { _, indexed in indexed }
    }
    func select(_ index: Int, shift: Bool) {
        if shift, let anchor {
            selection = base.union((min(anchor,index)...max(anchor,index)).filter { previews[$0]?.photo != false })
        } else {
            base = selection
            if selection.remove(index) == nil { selection.insert(index); anchor = index }
            else { anchor = nil }
        }
    }

    func startGallery() {
        let id = generation
        let args = ["Version":version]
        meters = Task {
            while id == generation && !offline {
                let bt = try? await request("wakeSignal")
                let wi = try? await request("wifiSignal",args)
                guard id == generation else { return }
                signal = bt ?? Value()
                wifi = wi ?? Value()
                await pause(3000)
            }
        }
        worker = Task {
            var rounds = 0, stable = 0
            var next = Date(), ping = Date()
            while generation == id && !offline {
                if importing { await pause(200); continue }
                do {
                    let scan = !summary["stalled"].flag && (summary["opening"].flag || summary["direct"].flag ||
                        (rounds < 36 && (summary["waiting"].flag || count == 0 || summary["expected"].int > count || stable < 5)))
                    scanning = scan || !refresh.isEmpty
                    if !refresh.isEmpty || (scan && Date() >= next) {
                        if !refresh.isEmpty { rounds = 0; stable = 0 }
                        if !refresh.isEmpty { previews.removeAll() }
                        let op = refresh.isEmpty ? "scanGallery" : refresh
                        refresh = ""
                        let data = try await request(op,args)
                        guard id == generation else { return }
                        stable = count == data["count"].int ? stable + 1 : 0
                        summary = data
                        page = min(page,pages-1)
                        if !data["opening"].flag { rounds += 1 }
                        next = Date().addingTimeInterval(data["opening"].flag ? 0.01 : data["direct"].flag ? 0.12 : 0.85)
                    } else if let i = (visible.lowerBound..<min(count,visible.upperBound+24)).first(where: { previews[$0] == nil }) {
                        let v: Value
                        do {
                            v = try await request("preview",["Version":version,"Index":i,"Option":visible.contains(i) ? "" : "preload"])
                        } catch let error as CameraError where !error.offline {
                            guard id == generation else { return }
                            previews[i] = Preview(Value(["name":"Preview unavailable","photo":false]))
                            selection.remove(i)
                            problem = error.message
                            continue
                        }
                        guard id == generation else { return }
                        previews[i] = Preview(v)
                        let day = v["day"].string
                        if !day.isEmpty { observed[day] = min(observed[day] ?? i,i) }
                        if !v["photo"].flag { selection.remove(i); base.remove(i) }
                        if previews.count > 120 { previews = previews.filter { abs($0.key-page*24) < 60 } }
                    } else if count > 0 && Date() >= ping {
                        _ = try await request("keepAlive",args)
                    } else { await pause(150); continue }
                    ping = Date().addingTimeInterval(3)
                } catch {
                    guard id == generation else { return }
                    fail(error)
                    scanning = false
                    await pause(1200)
                }
            }
        }
    }

    // A cancelled transfer returns a normal response so the UI can keep a
    // usable session, or show cached previews if the socket had to be closed.
    func completePhoto(_ saved: Value, index: Int) -> Bool {
        if saved["stopped"].flag {
            stopped = true
            offline = saved["offline"].flag
            return false
        }
        guard !saved["name"].string.isEmpty && saved["size"].int > 0 else {
            problem = "The camera did not confirm a saved file."
            return false
        }
        done += 1
        message = saved["name"].string
        selection.remove(index)
        return true
    }

    func importPhotos() {
        guard !importing, !offline, !selection.isEmpty else { return }
        let items = selection.sorted()
        importing = true
        stopped = false
        started = Date()
        problem = ""
        message = ""
        done = 0
        total = items.count
        anchor = nil
        Task {
            for i in items {
                if stopped { break }
                token += 1
                let args = ["Index":i,"Token":token,"Version":version]
                progress = Value(["name":previews[i]?.name ?? "Preparing photo…"])
                let monitor = Task {
                    while !Task.isCancelled {
                        if stopped { _ = try? await request("stopImport",args) }
                        if let sample = try? await request("importProgress",args), !Task.isCancelled, sample["size"].int > 0 {
                            progress = sample
                        }
                        await pause(160)
                    }
                }
                defer { monitor.cancel() }
                do {
                    if previews[i]?.photo != true {
                        let check = try await request("photoType",args)
                        if !check.flag { selection.remove(i); total -= 1; continue }
                    }
                    guard !stopped else { break }
                    let saved = try await request("import",args)
                    guard completePhoto(saved,index:i) else { break }
                } catch {
                    if !stopped || (error as? CameraError)?.offline == true { fail(error) }
                    break
                }
            }
            _ = try? await request("batchEnd",["Version":version,"Count":total,"Done":done,"Stopped":stopped])
            message = (stopped ? "Stopped · " : "") + "\(done) of \(total) saved" + (done == 1 ? " · \(message)" : "")
            importing = false
        }
    }
}

struct ImportPanel: View {
    let model: Session
    func eta(_ seconds: Double) -> String {
        guard seconds.isFinite, seconds > 0 else { return "Estimating…" }
        let n = Int(ceil(min(seconds,864000)))
        return n >= 60 ? "About \(n/60)m \(n%60)s left" : "About \(n)s left"
    }
    var body: some View {
        let p = model.progress
        let rate = p["rate"].raw as? Double ?? 0
        let size = p["size"].int, received = p["received"].int
        let fraction = min(1,Double(received)/Double(max(1,size)))
        let overall = (Double(model.done)+fraction)/Double(max(model.total,1))
        VStack(alignment:.leading,spacing:8) {
            HStack {
                Text("\(model.done) of \(model.total) saved · \(Int(overall*100))%").bold()
                Spacer()
                Text(eta(Date().timeIntervalSince(model.started)*(1-overall)/overall))
                Button(model.stopped ? "Stopping…" : "Stop", role:.destructive) { model.stopped = true }.disabled(model.stopped)
            }
            ProgressView(value:overall).accessibilityLabel("Overall import")
            HStack {
                Text(p["name"].string).lineLimit(1)
                Spacer()
                if size > 0 {
                    Text("\(bytes(received)) of \(bytes(size)) · \(Int(fraction*100))%")
                    if rate > 0 { Text(String(format:"%.2f MB/s",rate)); Text(eta(Double(size-received)/1e6/rate)) }
                }
            }
            ProgressView(value:fraction).accessibilityLabel("Current photo")
        }.monospacedDigit().padding().background(Color(nsColor:.controlBackgroundColor),in:.rect(cornerRadius:16))
    }
}

struct Gallery: View {
    @Bindable var model: Session
    @State private var scroll = ScrollPosition(edge:.top)
    var body: some View {
        VStack(spacing:12) {
            ViewThatFits(in:.horizontal) {
                HStack(spacing:12) { heading.fixedSize(); Spacer(); controls }
                VStack(alignment:.leading,spacing:8) { heading; controls }
            }.disabled(model.importing || model.offline)
            if model.importing { ImportPanel(model:model) }
            if model.count == 0 {
                if let data = Data(base64Encoded:model.summary["cover"].string), let cover = NSImage(data:data) {
                    Image(nsImage:cover).resizable().scaledToFit().frame(maxHeight:160)
                }
                ContentUnavailableView(model.scanning ? "Reading photo list…" : "No photos received",systemImage:"photo.stack",description:Text(model.summary["stage"].string))
            }
            ScrollView {
                LazyVGrid(columns:[GridItem(.adaptive(minimum:186),spacing:12)],spacing:14) {
                    ForEach(model.visible,id:\.self) { i in
                        let thumb = model.previews[i]
                        let selected = model.selection.contains(i)
                        Button {
                            model.select(i,shift:NSEvent.modifierFlags.contains(.shift))
                        } label: {
                            VStack {
                                ZStack {
                                    Color(nsColor:.controlBackgroundColor)
                                    if let image = thumb?.image { Image(nsImage:image).resizable().scaledToFit() }
                                    else if thumb == nil { ProgressView().controlSize(.small) }
                                    else { Image(systemName:"photo") }
                                }.frame(height:146).clipShape(.rect(cornerRadius:10))
                                Text(thumb?.name ?? "Photo \(i+1)").lineLimit(1).font(.caption.monospaced())
                            }.padding(5)
                            .overlay { RoundedRectangle(cornerRadius:14).stroke(selected ? Color.accentColor : .clear,lineWidth:3) }
                            .overlay(alignment:.topTrailing) {
                                if selected { Image(systemName:"checkmark.circle.fill").symbolRenderingMode(.palette).foregroundStyle(.white,Color.accentColor).font(.title2).padding(8) }
                            }.contentShape(Rectangle())
                        }.buttonStyle(.plain).disabled(thumb?.photo != true || model.importing)
                        .accessibilityAddTraits(selected ? .isSelected : [])
                    }
                }.scrollTargetLayout().padding(4)
            }.scrollPosition($scroll).onChange(of:model.page) { scroll.scrollTo(edge:.top) }
            HStack {
                Button("Previous", systemImage:"chevron.left") { model.page -= 1 }.disabled(model.page == 0)
                Text("\(model.page+1) / \(model.pages)").monospacedDigit()
                Button("Next",systemImage:"chevron.right") { model.page += 1 }.disabled(model.page+1 >= model.pages)
            }.labelStyle(.iconOnly)
        }.padding()
    }

    private var heading: some View {
            HStack {
                VStack(alignment:.leading,spacing:2) {
                    Text("\(model.count) camera items").font(.title2.bold())
                    if !model.offline {
                        Text("X-E5 · Gallery connected" + (model.origin.isEmpty ? "" : " · " + model.origin))
                            .font(.caption).foregroundStyle(.secondary)
                    }
                }
                if model.scanning { ProgressView().controlSize(.small) }
                Text(model.summary["raw"]["Status"].string).font(.caption).foregroundStyle(.secondary).lineLimit(1)
            }
    }

    private var controls: some View {
        HStack(spacing:10) {
                Menu("Shooting date") {
                    ForEach(model.dates.keys.sorted(by: >),id:\.self) { day in
                        Button(day) { if let index = model.dates[day] { model.page = index/24; scroll.scrollTo(id:index,anchor:.top) } }
                    }
                }.fixedSize().disabled(model.dates.isEmpty)
                Button("Refresh",systemImage:"arrow.clockwise") { model.refresh = "refreshGallery" }.labelStyle(.iconOnly)
                if model.summary["stalled"].flag || model.count == 0 {
                    Button("Clear filter") { model.refresh = "clearFilter" }
                }
                Divider().frame(height:18)
                HStack {
                Button("Select all") {
                    model.anchor = nil
                    model.selection.formUnion(model.visible.filter { model.previews[$0]?.photo != false })
                }.help("Select all photos on this page")
                Button("Clear") { model.selection.removeAll(); model.anchor = nil }.disabled(model.selection.isEmpty)
                Divider().frame(height:18)
                Button("Import \(model.selection.count)",systemImage:"square.and.arrow.down",action:model.importPhotos)
                    .buttonStyle(.glassProminent).disabled(model.selection.isEmpty)
            }.fixedSize()
        }.fixedSize()
    }
}
