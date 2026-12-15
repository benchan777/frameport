import SwiftUI

struct ImportPlan {
    let all: [Int]
    let fresh: [Int]
    let newOnly: Bool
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
        selection = []; base = []; anchor = nil; page = 0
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
    func inspect(_ filter:String? = nil, newOnly:Bool = false) {
        guard checking.isEmpty, !importing, !offline else { return }
        if filter == "All" && !newOnly { resetView(); return }
        let epoch = generation
        checking = "Checking photos…"
        message = ""
        checkTask = Task {
            defer { if !Task.isCancelled { cancelCheck() } }
            do {
                var records = [Value]()
                if filter != nil || newOnly {
                    var cursor = 0
                    while true {
                        checking = "Checking photos · \(cursor) of \(cameraCount)"
                        let data = try await request("catalogue",["Version":version,"Index":cursor,"Option":filter ?? format])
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
                let fresh = flat.filter { !$0["Saved"].flag }.map { $0["Index"].int }
                marked.formUnion(Set(ids).subtracting(fresh))
                if let filter { resetView(filter,records); return }
                if ids.isEmpty || (newOnly && fresh.isEmpty) {
                    message = "No matching photos to import."
                } else if !newOnly && ids.count == fresh.count {
                    importPhotos(ids)
                } else {
                    plan = ImportPlan(all:ids,fresh:fresh,newOnly:newOnly)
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
                        Button(name) { model.inspect(name) }
                    }
                } label: { Label(model.format,systemImage:"line.3.horizontal.decrease.circle") }
                .fixedSize().help("Prefer RAW hides matching JPEGs. Pairs imports both files together.")
                .disabled(model.scanning || model.cameraCount == 0 || !model.selection.isEmpty)
                Button("Import new…") { model.inspect(newOnly:true) }
                    .disabled(model.scanning || model.count == 0 || !model.selection.isEmpty)
                if model.format == "Pairs" { Text("One tile imports both files").font(.caption) }
            } else {
                ProgressView().controlSize(.small)
                Text(model.checking)
                Button("Stop") { model.cancelCheck() }
            }
            Spacer()
        }.disabled(model.importing || model.offline)
        .confirmationDialog("Review import",isPresented:Binding(get:{model.plan != nil},set:{ if !$0 { model.plan = nil } }),titleVisibility:.visible,presenting:model.plan) { plan in
            if !plan.fresh.isEmpty {
                Button("Import \(plan.fresh.count) new") { model.importPhotos(plan.fresh) }
            }
            if !plan.newOnly {
                Button("Import all \(plan.all.count) including copies") { model.importPhotos(plan.all) }
            }
            Button("Cancel",role:.cancel) {}
        } message: { plan in
            Text("\(plan.all.count - plan.fresh.count) of \(plan.all.count) files were previously imported on this Mac. History starts with this release and includes all destinations.")
        }
    }
}

struct PhotoViewer: View {
    @Bindable var model:Session
    @State private var image:CGImage?
    @State private var status = ""
    @State private var scale = 1.0
    @State private var origin:CGSize = .zero
    @GestureState private var pinch:CGFloat = 1
    @GestureState private var drag:CGSize = .zero
    @State private var enlarged = false
    var body: some View {
        let i = model.viewing ?? 0
        let tile = model.thumbnail(i)
        VStack {
            HStack {
                Button("Close") { model.viewing = nil }.keyboardShortcut(.cancelAction)
                Spacer()
                Text(tile?.name ?? "Photo \(i+1)").bold()
                Spacer()
                Button(model.selection.contains(i) ? "Deselect" : "Select") { model.select(i,shift:false) }.disabled(tile?.photo != true)
            }
            ZStack {
                Color.black
                if let shown = image ?? tile?.image {
                    Image(decorative:shown,scale:1).resizable().scaledToFit()
                        .scaleEffect(min(8,max(1,scale*pinch)))
                        .offset(x:origin.width+drag.width,y:origin.height+drag.height)
                } else if status == "Loading preview…" { ProgressView() }
            }.clipped().contentShape(Rectangle())
            .gesture(MagnifyGesture().updating($pinch){ v,state,_ in state = v.magnification }.onEnded{ v in
                scale = min(8,max(1,scale*v.magnification)); if scale == 1 { origin = .zero }
            })
            .simultaneousGesture(DragGesture().updating($drag){ v,state,_ in if scale>1 { state = v.translation } }.onEnded { v in
                if scale>1 { origin.width += v.translation.width; origin.height += v.translation.height }
            })
            HStack {
                Button("Previous") { model.viewing = i-1 }.keyboardShortcut(.leftArrow,modifiers:[]).disabled(i==0)
                Text("\(i+1) / \(model.count)")
                Button("Next") { model.viewing = i+1 }.keyboardShortcut(.rightArrow,modifiers:[]).disabled(i+1>=model.count)
                Spacer()
                Text(status).font(.caption)
                Button("−") { scale = max(1,scale/1.5); origin = .zero }
                Button("Fit") { scale = 1; origin = .zero }
                Button("+") { scale = min(8,scale*1.5) }
            }
        }.padding().frame(maxWidth:.infinity,maxHeight:.infinity).background(Color.black).environment(\.colorScheme,.dark)
        .onAppear {
            if let w = NSApp.keyWindow, !w.styleMask.contains(.fullScreen) { enlarged = true; w.toggleFullScreen(nil) }
        }.onDisappear {
            if enlarged, let w = NSApp.keyWindow, w.styleMask.contains(.fullScreen) { w.toggleFullScreen(nil) }
        }.task(id:i) {
            image = nil; scale = 1; origin = .zero; model.page = i/24
            status = "Loading preview…"
            let args = ["Index":model.source(i),"Version":model.version]
            do {
                if model.thumbnail(i) == nil {
                    let v = try await request("preview",args)
                    let thumb = await Preview.decode(v.imageData)
                    try Task.checkCancellation()
                    if v["saved"].flag { model.marked.insert(model.source(i)) }
                    model.cache(Preview(name:v["name"].string,photo:v["photo"].flag,image:thumb,bytes:v["size"].int),at:i)
                }
                try await Task.sleep(for:.milliseconds(220))
                guard model.thumbnail(i)?.photo == true else { status = "Preview unavailable"; return }
                let v = try await request("largePreview",args)
                let large = await Preview.decode(v.imageData,limit:4096)
                try Task.checkCancellation()
                image = large
                status = large == nil ? "Thumbnail only" : "Preview"
            } catch { if !Task.isCancelled { status = "Thumbnail only" } }
        }
    }
}
