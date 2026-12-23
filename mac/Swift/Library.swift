import SwiftUI

struct ImportPlan {
    let all: [Int]
    let fresh: [Int]
}

extension Session {
    var cameraCount: Int { summary["count"].int }
    func source(_ i:Int) -> Int { rows?[safe:i]?["Index"].int ?? i }
    func files(_ i:Int) -> [Int] {
        let first = source(i)
        if let mate = rows?[safe:i]?["Pair"].fields["Index"] as? Int { return [first,mate] }
        return [first]
    }
    func resetView(_ filter:String = "All", _ list:[Value]? = nil) {
        format = filter
        rows = list
        viewID += 1
        selection = []; base = []; anchor = nil; beforeClick = nil; page = 0
        observed = [:]; previews.removeAll()
        tileUpdates.forEach { $0.revision &+= 1 }
        if let list {
            for (i,row) in list.enumerated() {
                let day = row["Day"].string
                if !day.isEmpty && observed[day] == nil { observed[day] = i }
            }
        }
        galleryWait?.cancel()
    }
    func cancelCheck() {
        checkTask?.cancel()
        checkTask = nil
        checking = ""
        galleryWait?.cancel()
    }
    func verifiedCopies(_ ids:[Int]) async throws -> [Int:String] {
        let revision = copyRevision, epoch = generation
        var paths = [Int:String]()
        for start in stride(from:0,to:ids.count,by:48) {
            let slice = Array(ids[start..<min(start+48,ids.count)])
            let result = try await request("localCopies",["Version":version,"Indices":slice])
            try Task.checkCancellation()
            guard revision == copyRevision, epoch == generation else { throw CancellationError() }
            for i in slice where !result[String(i)].string.isEmpty { paths[i] = result[String(i)].string }
        }
        return paths
    }
    func inspect(_ filter:String? = nil, refreshing:Bool = false) {
        guard checking.isEmpty, !importing, !offline else { return }
        if filter == "All" { resetView(); return }
        let epoch = generation
        checking = "Checking photos…"
        message = ""
        checkTask = Task {
            defer { if !Task.isCancelled { cancelCheck() } }
            do {
                var records = [Value]()
                if let filter {
                    var cursor = 0
                    while true {
                        checking = "Checking photos · \(cursor) of \(cameraCount)"
                        let data = try await request("catalogue",["Version":version,"Index":cursor,"Option":filter])
                        try Task.checkCancellation()
                        if data.fields["rows"] != nil { records = data["rows"].array; break }
                        cursor = data["next"].int
                    }
                } else {
                    let ids = selection.sorted().flatMap { files($0) }
                    for start in stride(from:0,to:ids.count,by:12) {
                        checking = "Checking selection · \(start) of \(ids.count)"
                        let slice = Array(ids[start..<min(start+12,ids.count)])
                        let data = try await request("catalogue",["Version":version,"Indices":slice])
                        try Task.checkCancellation()
                        records += data["rows"].array
                    }
                }
                guard generation == epoch else { return }
                let flat = records.flatMap { row in
                    row["Pair"].fields.isEmpty ? [row] : [row,row["Pair"]]
                }
                let ids = flat.map { $0["Index"].int }
                if let filter {
                    if refreshing {
                        let oldPage = page
                        let chosen = Set(selection.flatMap { files($0) })
                        let images = Dictionary(uniqueKeysWithValues:previews.compactMap { i,p in
                            p.image == nil ? nil : (source(i),p)
                        } as [(Int,Preview)])
                        resetView(filter,records)
                        page = min(oldPage,pages-1)
                        for i in records.indices {
                            if let p = images[source(i)] { previews[i] = p }
                            if files(i).contains(where:chosen.contains) { selection.insert(i) }
                        }
                    } else { resetView(filter,records) }
                    return
                }
                let paths = try await verifiedCopies(ids)
                for i in ids { localPaths[i] = paths[i] }
                let fresh = ids.filter { paths[$0] == nil }
                if ids.isEmpty {
                    message = "No matching photos to import."
                } else if ids.count == fresh.count {
                    importPhotos(ids)
                } else {
                    plan = ImportPlan(all:ids,fresh:fresh)
                }
            } catch { if !Task.isCancelled { fail(error) } }
        }
    }
}
private extension Array {
    subscript(safe i:Int) -> Element? { indices.contains(i) ? self[i] : nil }
}

struct LibraryActions: View {
    @Bindable var model:Session
    var body: some View {
        HStack {
            if model.checking.isEmpty {
                Menu {
                    ForEach(["All","RAW","JPEG","Prefer RAW","Pairs"],id:\.self) { name in
                        Button(name == "All" ? "All formats" : name) { model.inspect(name) }
                    }
                } label: { Label(model.format == "All" ? "All formats" : model.format,systemImage:"line.3.horizontal.decrease.circle") }
                .fixedSize().help("Prefer RAW hides matching JPEGs. Pairs imports both files together.")
                .disabled(model.scanning || model.cameraCount == 0 || !model.selection.isEmpty)

            } else {
                ProgressView().controlSize(.small)
                Text(model.checking)
                Button("Stop") { model.cancelCheck() }
            }
        }.disabled(model.importing || model.offline)
        .confirmationDialog("Review import",isPresented:Binding(get:{model.plan != nil},set:{ if !$0 { model.plan = nil } }),titleVisibility:.visible,presenting:model.plan) { plan in
            if !plan.fresh.isEmpty {
                Button("Skip duplicates and import \(plan.fresh.count)") { model.importPhotos(plan.fresh) }
            }
            Button("Import all \(plan.all.count) including copies") { model.importPhotos(plan.all) }
            Button("Cancel",role:.cancel) {}
        } message: { plan in
            Text("\(plan.all.count - plan.fresh.count) of \(plan.all.count) files already exist in the current import folder.")
        }
    }
}

struct PhotoViewer: View {
    @Bindable var model:Session
    @State private var image:CGImage?
    @State private var status = ""
    @State private var transform = PreviewTransform()
    @State private var controls = true
    @State private var viewport = CGSize.zero
    @Environment(\.displayScale) private var density

    var body: some View {
        let i = model.viewing ?? 0
        let tile = model.thumbnail(i)
        let shown = image ?? tile?.image
        let actual = shown.map { PreviewTransform.actualScale(width:$0.width,height:$0.height,viewport:viewport,density:density) } ?? 1
        let chosen = model.selection.contains(i)
        VStack(spacing:0) {
            HStack {
                Button { model.viewing = nil } label: {
                    Label("Close preview",systemImage:"xmark").labelStyle(.iconOnly).frame(width:32,height:32)
                }.keyboardShortcut(.cancelAction).help("Close preview (Esc)")
                Spacer()
                Button { model.select(i,shift:false) } label: {
                    Label(chosen ? "Selected" : "Select",systemImage:chosen ? "checkmark.circle.fill" : "circle")
                        .font(.headline).imageScale(.large).foregroundStyle(chosen ? Color.accentColor : Color.white)
                }.disabled(tile?.photo != true)
            }.overlay { Text(tile?.name ?? "Photo \(i+1)").lineLimit(1).bold().padding(.horizontal,110) }
                .frame(height:40).padding(.horizontal,14)
                .overlay(alignment:.bottom) {
                    if status == "Loading preview…" {
                        ProgressView()
                            .progressViewStyle(.linear)
                            .controlSize(.small)
                            .tint(.white.opacity(0.8))
                            .frame(width:96, height:2)
                            .clipped()
                            .accessibilityLabel(status)
                            .allowsHitTesting(false)
                    }
                }
                .opacity(controls ? 1 : 0).allowsHitTesting(controls)
            ZStack {
                Color.black
                if let shown {
                    PreviewCanvas(photo:shown,transform:$transform,toggle:{ controls.toggle() },actual:actual).id(i)
                }
            }.onGeometryChange(for:CGSize.self) { $0.size } action: { viewport = $0 }
            HStack(spacing:14) {
                Button("Previous photo",systemImage:"chevron.left") { model.viewing = i-1 }
                    .keyboardShortcut(.leftArrow,modifiers:[]).disabled(i==0)
                Text("\(i+1) / \(model.count)").monospacedDigit()
                Button("Next photo",systemImage:"chevron.right") { model.viewing = i+1 }
                    .keyboardShortcut(.rightArrow,modifiers:[]).disabled(i+1>=model.count)
            }.frame(maxWidth:.infinity).frame(height:40)
            .overlay(alignment:.leading) {
                if !status.isEmpty && status != "Loading preview…" { Text(status).font(.caption).foregroundStyle(.secondary) }
            }
            .overlay(alignment:.trailing) {
                HStack(spacing:12) {
                    Button("Zoom out",systemImage:"minus") { transform.zoom(1/1.5) }.disabled(transform.scale <= 1)
                    Button("\(Int((transform.scale / max(0.001,actual) * 100).rounded()))%") { transform = PreviewTransform() }
                        .monospacedDigit().help("Fit to window")
                    Button("Zoom in",systemImage:"plus") { transform.zoom(1.5) }.disabled(transform.scale >= 8)
                }.disabled(shown == nil)
            }.labelStyle(.iconOnly).font(.headline).foregroundStyle(.white).padding(.horizontal,20)
                .opacity(controls ? 1 : 0).allowsHitTesting(controls)
        }.buttonStyle(.plain).frame(maxWidth:.infinity,maxHeight:.infinity).background(Color.black).environment(\.colorScheme,.dark)
        .background {
            Button("Close preview") { model.viewing = nil }.keyboardShortcut(.space,modifiers:[]).opacity(0).accessibilityHidden(true)
        }
        .task(id:i) {
            image = nil; transform = PreviewTransform(); model.page = i/24
            status = "Loading preview…"
            let args = ["Index":model.source(i),"Version":model.version]
            do {
                if model.thumbnail(i) == nil {
                    let v = try await request("preview",args)
                    let thumb = await Preview.decode(v.imageData)
                    try Task.checkCancellation()
                    model.cache(Preview(name:v["name"].string,photo:v["photo"].flag,image:thumb,bytes:v["size"].int),at:i)
                }
                try await Task.sleep(for:.milliseconds(220))
                guard model.thumbnail(i)?.photo == true else { status = "Preview unavailable"; return }
                let v = try await request("largePreview",args)
                let large = await Preview.decode(v.imageData,limit:4096)
                try Task.checkCancellation()
                image = large
                status = large == nil ? "Thumbnail only" : ""
            } catch { if !Task.isCancelled { status = "Thumbnail only" } }
        }
    }
}
