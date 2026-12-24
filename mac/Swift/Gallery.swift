import SwiftUI
import UserNotifications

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
    // Real photo indices are nonnegative. Never recycle a skeleton as a photo.
    var gridIndices: Range<Int> { scanning && count == 0 ? -24..<0 : visible }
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
            var recheck = Set<Int>()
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
                        if refresh == "clearFilter" { resetView(); invalidateCopies() }
                        let op = refresh.isEmpty ? "scanGallery" : refresh
                        refresh = ""
                        let data = try await request(op,args)
                        guard id == generation else { return }
                        stable = count == data["count"].int ? stable + 1 : 0
                        if !summary.matches(data) { summary = data }
                        if op == "refreshGallery" {
                            invalidateCopies()
                            // Camera indices are append-only within this session.
                            for i in previews.filter({ $0.value.image == nil }).keys {
                                previews.removeValue(forKey:i)
                                tileUpdates[i % 24].revision &+= 1
                            }
                            recheck = Set(previews.keys.map { source($0) })
                            if rows != nil { inspect(format,refreshing:true) }
                        }
                        if page >= pages { page = pages-1 }
                        if !data["opening"].flag { rounds += 1 }
                        next = Date().addingTimeInterval(data["opening"].flag ? 0.01 : data["direct"].flag ? 0.12 : 0.85)
                    } else if !windowHidden, viewing == nil, let i = (visible.lowerBound..<min(count,visible.upperBound + (underPressure ? 0 : 24))).first(where: { previews[$0] == nil || (visible.contains($0) && recheck.contains(source($0))) }) {
                        let revision = viewID
                        let validating = recheck.remove(source(i)) != nil && previews[i]?.image != nil
                        let v: Value
                        do {
                            v = try await request("preview",["Version":version,"Index":source(i),"Option":validating ? "validate" : visible.contains(i) ? "" : "preload","ID":previews[i]?.key ?? ""])
                        } catch let error as CameraError where !error.offline {
                            guard id == generation else { return }
                            guard revision == viewID else { continue }
                            if validating { continue }
                            cache(Preview(name:"Preview unavailable",photo:false,image:nil), at:i)
                            selection.remove(i)
                            problem = error.message
                            continue
                        }
                        guard id == generation else { return }
                        if v["unchanged"].flag { ping = Date().addingTimeInterval(3); continue }
                        let image = await Preview.decode(v.imageData)
                        guard id == generation, !Task.isCancelled else { return }
                        guard revision == viewID else { continue }
                        cache(Preview(name:v["name"].string,photo:v["photo"].flag,image:image,bytes:v["size"].int,key:v["thumbnailKey"].string),at:i)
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

    // Keep preview I/O serial with originals. One visible tile per file boundary.
    func browseBetweenFiles() async {
        guard !windowHidden, !stopped, !underPressure,
              let i = visible.first(where:{ previews[$0] == nil }) else { return }
        guard let v = try? await request("preview",["Version":version,"Index":source(i)]) else { return }
        let image = await Preview.decode(v.imageData)
        cache(Preview(name:v["name"].string,photo:v["photo"].flag,image:image,bytes:v["size"].int,key:v["thumbnailKey"].string),at:i)
        let day = v["day"].string
        if !day.isEmpty { observed[day] = min(i,observed[day] ?? i) }
    }

    func importPhotos(_ items: [Int]) {
        guard !importing, !offline, !items.isEmpty else { return }
        let positions = Dictionary(uniqueKeysWithValues:(0..<count).flatMap { i in files(i).map { ($0,i) } })
        let importingIDs = Set(items)
        var missing = 0
        receipt = nil
        hideReceipt = false
        let batchStart = ProcessInfo.processInfo.systemUptime
        UNUserNotificationCenter.current().requestAuthorization(options:[.alert]) { _,_ in }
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
                currentPhoto = position
                progress = Value(["name":previews[position]?.name ?? "Preparing photo…"])
                updateDock()
                let monitor = Task {
                    while !Task.isCancelled {
                        if stopped { _ = try? await request("stopImport",args) }
                        if let sample = try? await request("importProgress",args), !Task.isCancelled, sample["size"].int > 0 {
                            if !progress.matches(sample) { progress = sample; updateDock() }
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
                    if !saved["tracked"].flag { missing += 1 }
                    if files(position).last != i && importingIDs.contains(files(position).last ?? i) { selection.insert(position) }
                    savedBytes += saved["size"].int
                    recentPhotos.append((saved["size"].int,max(0.001,ProcessInfo.processInfo.systemUptime-start)))
                    if recentPhotos.count > 5 { recentPhotos.removeFirst() }
                    if done < total && !stopped {
                        monitor.cancel()
                        progressWait?.cancel()
                        progress = Value(["name":"Preparing next photo…"])
                        await browseBetweenFiles()
                    }
                } catch {
                    if !stopped || (error as? CameraError)?.offline == true { fail(error) }
                    break
                }
            }
            _ = try? await request("batchEnd",["Version":version,"Count":total,"Done":done,"Stopped":stopped])
            message = (stopped ? "Stopped · " : "") + "\(done) of \(total) saved" + (done == 1 ? " · \(message)" : "")
            if missing > 0 { message += " · \(missing) without import history" }
            currentPhoto = nil
            NSApp.dockTile.badgeLabel = nil
            if done == total && !stopped && problem.isEmpty {
                finishedImport(since:batchStart)
                if missing == 0 { message = "" }
            }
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
        let overall = min(0.999,(Double(model.done)+fraction)/Double(max(model.total,1)))
        VStack(alignment:.leading,spacing:5) {
            HStack {
                Text(model.total == 1 ? "Importing 1 photo" : "Importing \(model.total) photos").bold()
                Spacer()
                Button(model.stopped ? "Stopping…" : "Stop import", role:.destructive) { model.stopped = true }.disabled(model.stopped)
            }
            if model.total > 1 {
                HStack {
                    Text("\(model.done) of \(model.total) saved · \(bytes(model.savedBytes + (model.done < model.total ? received : 0))) transferred · \(Int(overall*100))%")
                    Spacer()
                    Text(eta(model.remainingSeconds(size:size,received:received,rate:rate))).font(.title3.bold())
                }
                ProgressView(value:overall).controlSize(.large).accessibilityLabel("Overall import")
            }
            HStack(spacing:12) {
                if let i = model.currentPhoto, let image = model.thumbnail(i)?.image {
                    Image(decorative:image,scale:1).resizable().scaledToFit().frame(width:60,height:42)
                }
                VStack(alignment:.leading,spacing:3) {
                    Text(p["name"].string).lineLimit(1).truncationMode(.middle)
                    if size > 0 {
                        Text("\(bytes(received)) of \(bytes(size)) · \(Int(fraction*100))%" +
                             (rate > 0 ? String(format:" · %.2f MB/s",rate) : "")).foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if model.total == 1 && rate > 0 && size > 0 { Text(eta(Double(size-received)/1e6/rate)).font(.title3.bold()) }
            }
            ProgressView(value:fraction).controlSize(model.total == 1 ? .large : .small).accessibilityLabel("Current photo")
        }.monospacedDigit().padding(.horizontal,12).padding(.vertical,8).background(Color(nsColor:.controlBackgroundColor),in:.rect(cornerRadius:16))
    }
}

struct Gallery: View {
    @Bindable var model: Session
    @AppStorage("galleryTileSize") private var preferredSize = 0.0
    private var tileSize: Double { preferredSize > 0 ? preferredSize : model.suggestedSize }
    @State private var automaticColumns = 6
    private var columns: [GridItem] {
        if preferredSize > 0 { return [GridItem(.adaptive(minimum:preferredSize),spacing:12)] }
        return Array(repeating:GridItem(.flexible(),spacing:12),count:automaticColumns)
    }
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var scenePhase
    private var copyCheck: [Int] {
        guard scenePhase == .active, !model.windowHidden, !model.importing, model.checking.isEmpty,
              model.refresh.isEmpty, model.viewing == nil, !model.visible.isEmpty else { return [] }
        return [model.version, model.copyRevision, model.viewID, model.page, model.visible.count,
                model.visible.allSatisfy { model.thumbnail($0) != nil } ? 1 : 0]
    }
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
            if model.importing {
                ImportPanel(model:model)
                if model.visible.contains(where:{ model.thumbnail($0) == nil }) {
                    Text("Thumbnails load between files and resume after import.").font(.caption).foregroundStyle(.secondary)
                }
            }
            if !model.importing && !model.hideReceipt, let result = model.receipt { ImportReceipt(model:model,result:result) }
            if model.scanning { ProgressView().progressViewStyle(.linear).controlSize(.small) }
            if model.count == 0 && !model.scanning {
                ContentUnavailableView(model.rows != nil ? "No matching photos" : model.scanning ? "Reading photo list…" : "No photos received",systemImage:"photo.stack",description:Text(model.summary["stage"].string))
            }
            ScrollView {
                LazyVGrid(columns:columns,spacing:14) {
                    ForEach(model.gridIndices,id:\.self) { i in
                        if i < 0 {
                            RoundedRectangle(cornerRadius:10).fill(.secondary.opacity(0.18)).frame(height:tileSize*0.78)
                                .padding(.bottom,26).accessibilityHidden(true)
                        } else {
                            GalleryTile(model:model,i:i,height:tileSize*0.78)
                        }
                    }
                }.scrollTargetLayout().id(model.gridIndices.lowerBound < 0).padding(4)
            }.onGeometryChange(for:CGSize.self) { $0.size } action: { size in
                // Track the automatic layout even in manual mode so Auto
                // restores a fit for the current window without a resize.
                guard size.width > 400, size.height > 0 else { return }
                let fit = galleryFit(size)
                automaticColumns = fit.columns
                model.suggestedSize = fit.width
            }.scrollPosition($scroll).onChange(of:model.page) { scroll.scrollTo(edge:.top) }
        }.padding(.horizontal,16).padding(.vertical,10)
        .task(id:copyCheck) {
            guard !copyCheck.isEmpty else { return }
            let ids = model.visible.flatMap { model.files($0) }
            while !Task.isCancelled {
                let found = (try? await model.verifiedCopies(ids)) ?? [:]
                guard !Task.isCancelled else { return }
                if found != model.localPaths { model.localPaths = found }
                await pause(copyCheck.last == 1 ? 5000 : 1200)
            }
        }
        .animation(reduceMotion ? nil : .easeInOut(duration:0.2),value:model.importing)
        .background {
            if model.viewing == nil, !model.importing, model.checking.isEmpty,
               let i = model.visible.first(where:{ model.selection.contains($0) }) ?? model.selection.min() {
                Button("Preview selection") { model.viewing = i }
                    .keyboardShortcut(.space,modifiers:[]).opacity(0).accessibilityHidden(true)
            }
        }
    }

    private var heading: some View {
        VStack(alignment:.leading,spacing:2) {
            HStack(spacing:6) {
                Text(model.scanning && model.count == 0 ? "Loading photos…" : model.count == 1 ? "1 photo" : "\(model.count) photos")
                if !model.importing && !model.selection.isEmpty {
                    Text("· \(model.selection.count) selected").foregroundStyle(Color.accentColor)
                }
            }.font(.title2.bold())
            if !model.offline { Text("X-E5 · Connected").font(.caption).foregroundStyle(.secondary) }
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
                Button("Select page") {
                    model.anchor = nil
                    model.selection.formUnion(model.visible.filter { model.thumbnail($0)?.photo != false })
                }.help("Select all photos on this page")
                if !model.selection.isEmpty {
                    Button("Clear") { model.selection.removeAll(); model.anchor = nil }
                }
                Divider().frame(height:18)
                Button(model.importing ? "Importing…" : model.selection.isEmpty ? "Import" : model.selection.count == 1 ? "Import 1 photo" : "Import \(model.selection.count) photos",systemImage:"square.and.arrow.down",action:{ model.inspect() })
                    .buttonStyle(.glassProminent).tint(Color.accentColor).disabled(model.selection.isEmpty)
        }.fixedSize().disabled(!model.checking.isEmpty || model.viewing != nil)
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
        let files = model.files(i)
        let paths = files.compactMap { model.localPaths[$0] }
        Button {
            guard !model.importing else { return }
            let event = NSApp.currentEvent
            let mouse = event?.type == .leftMouseUp || event?.type == .leftMouseDown
            model.clickTile(i,shift:NSEvent.modifierFlags.contains(.shift),double:mouse && event?.clickCount == 2)
        } label: {
            VStack {
                ZStack {
                    Color.secondary.opacity(0.16)
                    if let image = thumb?.image { Image(decorative:image,scale:1).resizable().scaledToFit() }
                    else if thumb == nil && !model.importing { ProgressView().controlSize(.small) }
                    else { Image(systemName:"photo") }
                }.frame(height:height).clipShape(.rect(cornerRadius:10))
                Text(thumb?.name ?? "Photo \(i+1)").lineLimit(1).font(.system(size:14,weight:.medium,design:.monospaced)).foregroundStyle(.primary)
            }.padding(5)
            .background(Color.primary.opacity(hovering ? 0.07 : 0),in:.rect(cornerRadius:14))
            .overlay { RoundedRectangle(cornerRadius:14).stroke(selected ? Color.accentColor : .clear,lineWidth:3) }
            .overlay(alignment:.topTrailing) {
                if selected { Image(systemName:"checkmark.circle.fill").symbolRenderingMode(.palette).foregroundStyle(.white,Color.accentColor).font(.title2).padding(8) }
            }.contentShape(Rectangle())
        }.buttonStyle(.plain).disabled(thumb?.photo != true)
        .allowsHitTesting(!model.importing)
        .overlay(alignment:.bottom) {
            if model.currentPhoto == i {
                ProgressView(value:min(1,Double(model.progress["received"].int)/Double(max(1,model.progress["size"].int))))
                    .padding(.horizontal,10).padding(.bottom,22).allowsHitTesting(false)
            }
        }
        .accessibilityAddTraits(selected ? .isSelected : [])
        .overlay(alignment:.bottomTrailing) {
            if !model.importing && hovering && thumb?.photo == true {
                Button { model.viewing = i } label: { Image(systemName:"arrow.up.left.and.arrow.down.right").padding(6) }
                    .buttonStyle(.borderless).background(.regularMaterial,in:Circle()).help("Open preview in window").padding(.bottom,24)
            }
        }
        .overlay(alignment:.topLeading) {
            HStack {
                if !paths.isEmpty {
                    let complete = paths.count == files.count
                    Label(complete ? "In this import folder" : "One of two files in this folder",
                          systemImage:complete ? "checkmark.circle.fill" : "circle.lefthalf.filled")
                        .labelStyle(.iconOnly).foregroundStyle(.secondary).help(paths.joined(separator:"\n"))
                }
                if files.count > 1 { Text("RAW + JPEG").font(.caption2) }
            }.padding(4).background(.regularMaterial,in:Capsule()).opacity(files.count > 1 || !paths.isEmpty ? 1 : 0)
        }
        .contextMenu {
            if !paths.isEmpty {
                Button("Show in Finder") {
                    NSWorkspace.shared.activateFileViewerSelecting(paths.map { URL(fileURLWithPath:$0) })
                }
            }
        }
        .onHover { hovering = $0 }
        .accessibilityAction(named:"Preview") { if !model.importing && thumb?.photo == true { model.viewing = i } }
        .disabled(!model.checking.isEmpty || model.viewing != nil)
    }
}

// Prefer full rows of 24. Account for tile padding, captions and gaps
// before choosing the largest image that fits without vertical scrolling.
func galleryFit(_ size: CGSize) -> (columns:Int, width:Double) {
    var best = (columns:2, width:0.0)
    for n in [2,3,4,6,8,12] {
        let rows = Double(24 / n)
        let width = (size.width - 8 - Double(n-1)*12) / Double(n) - 10
        let height = (size.height - 8 - (rows-1)*14) / rows - 36
        let fit = min(width, height / 0.78).rounded(.down)
        if width >= 154 && fit > best.width { best = (n, fit) }
    }
    if best.width < 154 {
        best.columns = [2,3,4,6,8,12].last { (size.width+4)/Double($0) >= 176 } ?? 2
        best.width = 154
    }
    return best
}

private struct PagePicker: View {
    let model: Session
    @Environment(\.dismiss) private var dismiss
    @State private var number = ""
    @State private var selection: TextSelection?
    @FocusState private var focused: Bool
    private var target: Int? {
        guard let page = Int(number), (1...model.pages).contains(page) else { return nil }
        return page - 1
    }
    private func jump(_ page: Int) {
        model.page = min(max(0,page),model.pages-1)
        dismiss()
    }
    var body: some View {
        VStack(alignment:.leading,spacing:12) {
            Text("Go to page").font(.headline)
            HStack {
                TextField("Page",text:$number,selection:$selection)
                    .focused($focused).onSubmit { if let target { jump(target) } }
                Text("of \(model.pages)").foregroundStyle(.secondary)
            }
            HStack {
                Button("First page") { jump(0) }
                Spacer()
                Button("Last page") { jump(model.pages-1) }
            }.buttonStyle(.link)
            HStack {
                Spacer()
                Button("Cancel") { dismiss() }.keyboardShortcut(.cancelAction)
                Button("Go") { if let target { jump(target) } }
                    .keyboardShortcut(.defaultAction).disabled(target == nil)
            }
        }.padding(16).frame(width:240).task {
            number = String(model.page+1)
            focused = true
            await Task.yield()
            selection = TextSelection(range:number.startIndex..<number.endIndex)
        }
    }
}

struct GalleryFooter: View {
    @Bindable var model: Session
    @AppStorage("galleryTileSize") private var preferredSize = 0.0
    private var tileSize: Double { preferredSize > 0 ? preferredSize : model.suggestedSize }
    @State private var jumping = false
    private var pager: some View {
        HStack(spacing:6) {
            Button("First page",systemImage:"backward.end.fill") { model.page = 0 }
                .keyboardShortcut(.leftArrow,modifiers:[.command,.shift]).disabled(model.page == 0)
            Button("Previous page",systemImage:"chevron.left") { model.page -= 1 }
                .keyboardShortcut(.leftArrow,modifiers:.command).disabled(model.page == 0)
            Button { jumping = true } label: {
                HStack(spacing:4) {
                    Text("Page \(model.page+1) of \(model.pages)")
                    Image(systemName:"chevron.down").font(.caption)
                }
            }.buttonStyle(.borderless).help("Jump to page")
                .popover(isPresented:$jumping,arrowEdge:.top) { PagePicker(model:model) }
            Button("Next page",systemImage:"chevron.right") { model.page += 1 }
                .keyboardShortcut(.rightArrow,modifiers:.command).disabled(model.page+1 >= model.pages)
            Button("Last page",systemImage:"forward.end.fill") { model.page = model.pages-1 }
                .keyboardShortcut(.rightArrow,modifiers:[.command,.shift]).disabled(model.page+1 >= model.pages)
            Divider().frame(height:14)
            Text("\(model.visible.lowerBound+1)–\(model.visible.upperBound) of \(model.count)")
                .foregroundStyle(.secondary)
        }.fixedSize().monospacedDigit().labelStyle(.iconOnly)
            .disabled(!model.checking.isEmpty || model.viewing != nil)
    }
    private var sizing: some View {
        HStack(spacing:6) {
            Button("Auto") { preferredSize = 0 }
                .foregroundStyle(preferredSize == 0 ? Color.accentColor : Color.primary)
                .help("Fit thumbnails automatically")
            Image(systemName:"photo").font(.caption)
            Slider(value:Binding(get:{ min(tileSize,280) },set:{ preferredSize = $0 }),in:120...280,step:2)
                .frame(width:100).accessibilityLabel("Thumbnail size")
                .simultaneousGesture(TapGesture(count:2).onEnded { preferredSize = 0 })
                .help("Double-click to restore automatic sizing")
            Image(systemName:"photo").font(.title3)
        }.fixedSize()
    }
    private var destination: some View {
        Menu {
            Button("Choose folder…") { model.destination("choose") }
            Button("Show in Finder") { model.destination("show") }
        } label: {
            Label(model.folder,systemImage:"folder").lineLimit(1).truncationMode(.middle)
        }.menuStyle(.borderlessButton).fixedSize(horizontal:false,vertical:true)
            .frame(maxWidth:model.phase == .gallery ? 175 : 450,alignment:.leading)
            .help(model.folder).disabled(model.importing)
    }
    var body: some View {
        VStack(spacing:4) {
            if model.phase == .gallery && model.count > 0 {
                ViewThatFits(in:.horizontal) {
                    HStack {
                        destination.frame(width:216,alignment:.leading)
                        Spacer()
                        pager
                        Spacer()
                        sizing.frame(width:216,alignment:.trailing)
                    }
                    VStack(spacing:6) {
                        pager
                        HStack { destination; Spacer(); sizing }
                    }
                }
            } else {
                HStack { destination; Spacer(); if model.phase == .gallery { sizing } }
            }
        }.padding(.horizontal,16).padding(.vertical,8).frame(minHeight:42)
    }
}
