import SwiftUI

// Consume estimates in selection order. The live progress calculation
// only needs the current file, total known bytes and unknown file count.
struct PendingBatch {
    private var known = 0
    private var unknown = 0
    private var current = 0

    init(_ sizes: [Int] = []) {
        for size in sizes {
            if size > 0 { known += size } else { unknown += 1 }
        }
    }
    mutating func begin(_ estimate: Int) {
        current = estimate
        if estimate > 0 { known -= estimate } else { unknown -= 1 }
    }
    func bytes(size: Int, average: Double) -> Double {
        let actual = size > 0 ? size : current
        return Double(known) + Double(unknown) * average + (actual > 0 ? Double(actual) : average)
    }
}

extension Session {
    var count: Int { rows?.count ?? cameraCount }
    var pages: Int { max(1, (count + 23) / 24) }
    var visible: Range<Int> { min(count,page*24)..<min(count,page*24+24) }
    var dates: [String:Int] {
        if rows != nil { return observed }
        return observed.merging(summary["dates"].raw as? [String:Int] ?? [:]) { _, indexed in indexed }
    }
    // The first click selects immediately. Undo just that click when
    // AppKit identifies a double-click, including an existing Shift range.
    func clickTile(_ i: Int, shift: Bool, double: Bool) {
        if double, let prior = beforeClick, prior.index == i {
            selection = prior.selection
            anchor = prior.anchor
            base = prior.base
            beforeClick = nil
            viewing = i
        } else {
            beforeClick = (i,selection,anchor,base)
            select(i,shift:shift)
        }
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

    // The main actor installs the sleeper before yielding. A page change,
    // refresh, import transition or disconnect cancels it immediately.
    func waitForGallery(_ milliseconds: Int) async {
        let sleeper = Task { await pause(milliseconds) }
        galleryWait = sleeper
        await sleeper.value
        galleryWait = nil
    }

    func updateMeters() {
        meters?.cancel()
        guard phase == .gallery, !windowHidden else { return }
        let id = generation
        let args = ["Version":version]
        meters = Task {
            while id == generation && !offline && !Task.isCancelled {
                let bt = try? await request("wakeSignal")
                guard !Task.isCancelled else { return }
                let wi = try? await request("wifiSignal",args)
                guard id == generation, !Task.isCancelled else { return }
                let b = bt ?? Value(), w = wi ?? Value()
                if !signal.matches(b) { signal = b }
                if !wifi.matches(w) { wifi = w }
                await pause(3000)
            }
        }
    }

    func startGallery() {
        let id = generation
        let args = ["Version":version]
        updateMeters()
        watchMemory()
        worker = Task {
            var rounds = 0, stable = 0
            var next = Date(), ping = Date()
            while generation == id && !offline {
                if importing || !checking.isEmpty { await waitForGallery(60_000); continue }
                do {
                    let scan = rows == nil && !summary["stalled"].flag && (summary["opening"].flag || summary["direct"].flag ||
                        (rounds < 36 && (summary["waiting"].flag || count == 0 || summary["expected"].int > count || stable < 5)))
                    let busy = scan || !refresh.isEmpty
                    if scanning != busy { scanning = busy }
                    if !refresh.isEmpty || (scan && Date() >= next) {
                        if !refresh.isEmpty { rounds = 0; stable = 0 }
                        if !refresh.isEmpty { resetView(); marked = [] }
                        let op = refresh.isEmpty ? "scanGallery" : refresh
                        refresh = ""
                        let data = try await request(op,args)
                        guard id == generation else { return }
                        stable = count == data["count"].int ? stable + 1 : 0
                        if !summary.matches(data) { summary = data }
                        if page >= pages { page = pages-1 }
                        if !data["opening"].flag { rounds += 1 }
                        next = Date().addingTimeInterval(data["opening"].flag ? 0.01 : data["direct"].flag ? 0.12 : 0.85)
                    } else if !windowHidden, viewing == nil, let i = (visible.lowerBound..<min(count,visible.upperBound + (underPressure ? 0 : 24))).first(where: { previews[$0] == nil }) {
                        let revision = viewID
                        let v: Value
                        do {
                            v = try await request("preview",["Version":version,"Index":source(i),"Option":visible.contains(i) ? "" : "preload"])
                        } catch let error as CameraError where !error.offline {
                            guard id == generation else { return }
                            guard revision == viewID else { continue }
                            cache(Preview(name:"Preview unavailable",photo:false,image:nil), at:i)
                            selection.remove(i)
                            problem = error.message
                            continue
                        }
                        guard id == generation else { return }
                        let image = await Preview.decode(v.imageData)
                        guard id == generation, !Task.isCancelled else { return }
                        guard revision == viewID else { continue }
                        if v["saved"].flag { marked.insert(source(i)) }
                        cache(Preview(name:v["name"].string,photo:v["photo"].flag,image:image,bytes:v["size"].int),at:i)
                        let day = v["day"].string
                        if !day.isEmpty && i < (observed[day] ?? Int.max) { observed[day] = i }
                        if !v["photo"].flag { selection.remove(i); base.remove(i) }
                    } else if cameraCount > 0 && Date() >= ping {
                        _ = try await request("keepAlive",args)
                    } else {
                        let deadline = min(scan ? next : Date.distantFuture, cameraCount > 0 ? ping : Date.distantFuture)
                        await waitForGallery(max(1,Int(min(60,deadline.timeIntervalSinceNow)*1000)))
                        continue
                    }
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

    func remainingSeconds(size: Int, received: Int, rate: Double) -> Double {
        let elapsed = recentPhotos.reduce(0.0) { $0 + $1.seconds }
        let recent = Double(recentPhotos.reduce(0) { $0 + $1.bytes }) / max(elapsed,0.001)
        let live = rate * 1e6
        let speed = recent > 0 && live > 0 ? recent*0.8 + live*0.2 : max(recent,live)
        guard speed > 0 else { return 0 }
        let average = done > 0 ? Double(savedBytes)/Double(done) : Double(size)
        let pending = batch.bytes(size:size,average:average)
        return max(0,pending-Double(received))/speed
    }

    func importPhotos(_ items: [Int]) {
        guard !importing, !offline, !items.isEmpty else { return }
        let positions = Dictionary(uniqueKeysWithValues:(0..<count).flatMap { i in files(i).map { ($0,i) } })
        let importingIDs = Set(items)
        var missing = 0
        importing = true
        stopped = false
        recentPhotos = []
        savedBytes = 0
        let sizes = items.map { id in positions[id].flatMap { source($0) == id ? previews[$0]?.bytes : nil } ?? 0 }
        batch = PendingBatch(sizes)
        problem = ""
        message = ""
        done = 0
        total = items.count
        anchor = nil
        Task {
            for (i, estimate) in zip(items,sizes) {
                if stopped { break }
                let start = ProcessInfo.processInfo.systemUptime
                batch.begin(estimate)
                token += 1
                let args = ["Index":i,"Token":token,"Version":version]
                let position = positions[i] ?? i
                progress = Value(["name":previews[position]?.name ?? "Preparing photo…"])
                let monitor = Task {
                    while !Task.isCancelled {
                        if stopped { _ = try? await request("stopImport",args) }
                        if let sample = try? await request("importProgress",args), !Task.isCancelled, sample["size"].int > 0 {
                            if !progress.matches(sample) { progress = sample }
                        }
                        guard !Task.isCancelled else { return }
                        let interval = progressInterval
                        let sleeper = Task { await pause(interval) }
                        progressWait = sleeper
                        await sleeper.value
                    }
                }
                defer { monitor.cancel(); progressWait?.cancel(); progressWait = nil }
                do {
                    guard !stopped else { break }
                    let saved = try await request("import",args)
                    guard completePhoto(saved,index:position) else { break }
                    if saved["tracked"].flag { marked.insert(i) } else { missing += 1 }
                    if files(position).last != i && importingIDs.contains(files(position).last ?? i) { selection.insert(position) }
                    savedBytes += saved["size"].int
                    recentPhotos.append((saved["size"].int,max(0.001,ProcessInfo.processInfo.systemUptime-start)))
                    if recentPhotos.count > 5 { recentPhotos.removeFirst() }
                } catch {
                    if !stopped || (error as? CameraError)?.offline == true { fail(error) }
                    break
                }
            }
            _ = try? await request("batchEnd",["Version":version,"Count":total,"Done":done,"Stopped":stopped])
            message = (stopped ? "Stopped · " : "") + "\(done) of \(total) saved" + (done == 1 ? " · \(message)" : "")
            if missing > 0 { message += " · \(missing) without import history" }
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
                Text(eta(model.remainingSeconds(size:size,received:received,rate:rate)))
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
    @AppStorage("galleryTileSize") private var tileSize = 186.0
    @State private var scroll = ScrollPosition(edge:.top)
    var body: some View {
        VStack(spacing:12) {
            ViewThatFits(in:.horizontal) {
                HStack(spacing:12) { heading.fixedSize(); Spacer(); filters; actions }.fixedSize(horizontal:false,vertical:true)
                VStack(spacing:8) {
                    HStack { heading; Spacer(); filters }
                    HStack { Spacer(); actions }
                }
            }.disabled(model.importing || model.offline)
            if model.importing { ImportPanel(model:model) }
            if model.count == 0 {
                GalleryCover(imageData:model.summary.imageData)
                ContentUnavailableView(model.rows != nil ? "No matching photos" : model.scanning ? "Reading photo list…" : "No photos received",systemImage:"photo.stack",description:Text(model.summary["stage"].string))
            }
            ScrollView {
                LazyVGrid(columns:[GridItem(.adaptive(minimum:tileSize),spacing:12)],spacing:14) {
                    ForEach(model.visible,id:\.self) { i in
                        GalleryTile(model:model,i:i,height:tileSize*0.78)
                    }
                }.scrollTargetLayout().padding(4)
            }.scrollPosition($scroll).onChange(of:model.page) { scroll.scrollTo(edge:.top) }
        }.padding(.horizontal,16).padding(.vertical,10)
        .background {
            if model.viewing == nil, !model.importing, model.checking.isEmpty,
               let i = model.visible.first(where:{ model.selection.contains($0) }) ?? model.selection.min() {
                Button("Preview selection") { model.viewing = i }
                    .keyboardShortcut(.space,modifiers:[]).opacity(0).accessibilityHidden(true)
            }
        }
    }

    private var heading: some View {
            HStack {
                VStack(alignment:.leading,spacing:2) {
                    Text(model.count == 1 ? "1 photo" : "\(model.count) photos").font(.title2.bold())
                    if !model.offline {
                        Text("X-E5 · Connected")
                            .font(.caption).foregroundStyle(.secondary)
                    }
                }
                if model.scanning { ProgressView().controlSize(.small) }

            }
    }

    private var filters: some View {
        HStack(spacing:10) {
            LibraryActions(model:model)
            if model.checking.isEmpty {
                Menu("Shooting date") {
                    ForEach(model.dates.keys.sorted(by: >),id:\.self) { day in
                        Button(day) { if let index = model.dates[day] { model.page = index/24; scroll.scrollTo(id:index,anchor:.top) } }
                    }
                }.fixedSize().disabled(model.dates.isEmpty)
                Button("Refresh",systemImage:"arrow.clockwise") { model.refresh = "refreshGallery" }.labelStyle(.iconOnly)
                if model.summary["stalled"].flag || model.cameraCount == 0 {
                    Button("Clear filter") { model.refresh = "clearFilter" }
                }
            }
        }.fixedSize()
    }

    private var actions: some View {
        HStack(spacing:10) {
                Divider().frame(height:18)
                Button("Select all") {
                    model.anchor = nil
                    model.selection.formUnion(model.visible.filter { model.thumbnail($0)?.photo != false })
                }.help("Select all photos on this page")
                Button("Clear") { model.selection.removeAll(); model.anchor = nil }.disabled(model.selection.isEmpty)
                Divider().frame(height:18)
                Button(model.selection.isEmpty ? "Import" : "Import \(model.selection.count)",systemImage:"square.and.arrow.down",action:{ model.inspect() })
                    .buttonStyle(.glassProminent).disabled(model.selection.isEmpty)
        }.fixedSize().disabled(!model.checking.isEmpty)
    }
}


private struct GalleryTile: View {
    let model: Session
    let i: Int
    let height: CGFloat
    @State private var hovering = false
    var body: some View {
        let thumb = model.thumbnail(i)
        let selected = model.selection.contains(i)
        Button {
            let event = NSApp.currentEvent
            let mouse = event?.type == .leftMouseUp || event?.type == .leftMouseDown
            model.clickTile(i,shift:NSEvent.modifierFlags.contains(.shift),double:mouse && event?.clickCount == 2)
        } label: {
            VStack {
                ZStack {
                    Color(nsColor:.controlBackgroundColor)
                    if let image = thumb?.image { Image(decorative:image,scale:1).resizable().scaledToFit() }
                    else if thumb == nil { ProgressView().controlSize(.small) }
                    else { Image(systemName:"photo") }
                }.frame(height:height).clipShape(.rect(cornerRadius:10))
                Text(thumb?.name ?? "Photo \(i+1)").lineLimit(1).font(.callout.monospaced())
            }.padding(5)
            .background(Color.primary.opacity(hovering ? 0.07 : 0),in:.rect(cornerRadius:14))
            .overlay { RoundedRectangle(cornerRadius:14).stroke(selected ? Color.accentColor : .clear,lineWidth:3) }
            .overlay(alignment:.topTrailing) {
                if selected { Image(systemName:"checkmark.circle.fill").symbolRenderingMode(.palette).foregroundStyle(.white,Color.accentColor).font(.title2).padding(8) }
            }.contentShape(Rectangle())
        }.buttonStyle(.plain).disabled(thumb?.photo != true || model.importing)
        .accessibilityAddTraits(selected ? .isSelected : [])
        .overlay(alignment:.bottomTrailing) {
            if hovering && thumb?.photo == true {
                Button { model.viewing = i } label: { Image(systemName:"arrow.up.left.and.arrow.down.right").padding(6) }
                    .buttonStyle(.borderless).background(.regularMaterial,in:Circle()).help("Open preview in window").padding(.bottom,24)
            }
        }
        .overlay(alignment:.topLeading) {
            HStack {
                if model.files(i).allSatisfy({ model.marked.contains($0) }) { Label("Imported",systemImage:"checkmark.circle.fill").labelStyle(.iconOnly).help("Previously imported") }
                if model.files(i).count > 1 { Text("RAW + JPEG").font(.caption2) }
            }.padding(4).background(.regularMaterial,in:Capsule()).opacity(model.files(i).count > 1 || model.marked.contains(model.source(i)) ? 1 : 0)
        }
        .onHover { hovering = $0 }
        .accessibilityAction(named:"Preview") { if thumb?.photo == true { model.viewing = i } }
        .disabled(model.importing || !model.checking.isEmpty)
    }
}

struct GalleryFooter: View {
    @Bindable var model: Session
    @AppStorage("galleryTileSize") private var tileSize = 186.0
    var body: some View {
        let gallery = model.phase == .gallery
        HStack {
            Menu {
                Button("Choose folder…") { model.destination("choose") }
                Button("Show in Finder") { model.destination("show") }
            } label: {
                Label(model.folder,systemImage:"folder").lineLimit(1).truncationMode(.middle)
            }.menuStyle(.borderlessButton).fixedSize(horizontal:false,vertical:true)
                .frame(maxWidth:gallery ? 175 : 450,alignment:.leading)
                .help(model.folder).disabled(model.importing)
            Spacer()
            if gallery {
                HStack(spacing:7) {
                    Image(systemName:"photo").font(.caption)
                    Slider(value:$tileSize,in:120...280,step:2).frame(width:100).accessibilityLabel("Thumbnail size")
                    Image(systemName:"photo").font(.title3)
                }.foregroundStyle(.secondary).help("Thumbnail size")
            }
        }.overlay {
            if gallery {
                HStack {
                    Button("Previous page",systemImage:"chevron.left") { model.page -= 1 }.disabled(model.page == 0)
                    Text("\(model.page+1) / \(model.pages)").monospacedDigit()
                    Button("Next page",systemImage:"chevron.right") { model.page += 1 }.disabled(model.page+1 >= model.pages)
                }.labelStyle(.iconOnly).disabled(!model.checking.isEmpty)
            }
        }.padding(.horizontal,16).frame(height:42)
    }
}
