import SwiftUI

// Exercise the native bridge on a clean runner without scanning or touching a camera.
@MainActor func smokeTest(_ model: Session) async throws {
    precondition(galleryFit(CGSize(width:1640,height:1120)).columns == 6)
    precondition(galleryFit(CGSize(width:800,height:500)).width >= 154)
    let screen = NSRect(x:-1024,y:20,width:1024,height:720)
    precondition(WindowSizing.fitted(NSSize(width:1280,height:900),around:.zero,in:screen) == screen)
    let setup = WindowSizing.fitted(NSSize(width:620,height:660),around:screen,in:screen)
    precondition(setup.midX == screen.midX && setup.midY == screen.midY && setup.width == 620)
    var zoom = PreviewTransform()
    let viewport = CGSize(width: 600, height: 400)
    precondition(PreviewTransform.actualScale(width:3600,height:2400,viewport:viewport,density:2) == 3)
    precondition(Meter.quality(-81,bluetooth:true) == "Weak")
    precondition(Meter.quality(-72,bluetooth:false) == "Good")
    precondition(Meter.quality(-60,bluetooth:false) == "Strong")
    zoom.zoom(2, at: CGPoint(x: 100, y: -45))
    precondition(zoom.bounded(viewport, aspect: 1.5) == CGSize(width: -100, height: 45))
    zoom.offset = CGSize(width: 900, height: -900)
    precondition(zoom.bounded(viewport, aspect: 1.5) == CGSize(width: 300, height: -200))
    precondition(zoom.bounded(viewport, aspect: 0.5) == CGSize(width: 0, height: -200))
    zoom.zoom(10)
    precondition(zoom.scale == 8)
    zoom.zoom(0.01)
    precondition(zoom.scale == 1 && zoom.offset == .zero)
    precondition(CameraReading.formatted("total_operation_second","443506",group:"Counters") == "123 h 11 min")
    precondition(CameraReading.formatted("cmos_cleaning_datetime","2000-00-00-00:08:00",group:"Dates") == "Not available")
    precondition(CameraReading.formatted("sensor_dust_check_datetime","2025-02-29",group:"Dates") == "Not available")
    precondition(CameraReading.formatted("sensor_dust_check_datetime","2024-02-29",group:"Dates") != "Not available")
    precondition(CameraReading.label("usb_insertion_count") == "USB connections")
    precondition(CameraReading.label("IPTC metadata") == "IPTC metadata")
    let prefs = try await request("preferences")
    precondition(prefs["version"].string == "0.53.10")
    for op in ["intervalStatus","wakeSignal","backupList","radio","destination","thumbUsage","backupStatus"] {
        _ = try await request(op)
    }
    do {
        _ = try await request("backupConfirm",["Ticket":"expired"])
        preconditionFailure("Accepted a stale confirmation")
    } catch let error as CameraError { precondition(error.message.contains("expired")) }
    precondition(NSImage(named:"XE5") != nil, "Missing camera art")
    try await checkGalleryWorker()
    let filtered = Session()
    filtered.summary = Value(["count":7])
    filtered.resetView("Pairs", [Value(["Index":3, "Pair":["Index":6]])])
    precondition(filtered.count == 1 && filtered.files(0) == [3,6])
    filtered.resetView()
    precondition(filtered.count == 7 && filtered.files(0) == [0])
    let test = Session()
    for (input, expected) in [("", "192.168.0.1"), ("   ", "192.168.0.1"), (" 192.168.5.1 ", "192.168.5.1")] {
        test.address = input
        for epoch in [1, 27] {
            let args = test.joinArguments(epoch:epoch)
            precondition(args["Token"] as? Int == epoch && args["IP"] as? String == expected)
        }
    }
    test.manual = true
    test.autoJoin = false
    test.resetManualSetup()
    precondition(!test.manual && test.autoJoin && test.ip == "192.168.0.1")
    test.summary = Value(["count":49,"dates":["2026-12-01":24]])
    test.select(2,shift:false)
    test.select(7,shift:true)
    precondition(test.selection == Set(2...7))
    test.select(4,shift:true)
    precondition(test.selection == Set(2...4))
    test.clickTile(8,shift:true,double:false)
    test.clickTile(8,shift:true,double:true)
    precondition(test.selection == Set(2...4) && test.anchor == 2 && test.viewing == 8)
    test.viewing = nil
    let cancelled = Value(["stopped":true,"offline":true])
    precondition(!test.completePhoto(cancelled,index:2) && test.done == 0 && test.selection.contains(2) && test.offline)
    test.stopped = false
    test.offline = false
    precondition(test.completePhoto(Value(["name":"sample.RAF","size":100]),index:2) && test.done == 1 && !test.selection.contains(2))
    test.batch = PendingBatch([8000000,2000000])
    test.batch.begin(8000000)
    var pending = PendingBatch([0,200,0])
    pending.begin(0)
    precondition(pending.bytes(size:100,average:50) == 350)
    pending.begin(200)
    precondition(pending.bytes(size:0,average:50) == 250)
    pending.begin(0)
    precondition(pending.bytes(size:0,average:50) == 50)
    test.recentPhotos = [(4000000,1.0),(6000000,4.0)]
    precondition(test.remainingSeconds(size:0,received:0,rate:0) == 5)
    precondition(test.remainingSeconds(size:8000000,received:4000000,rate:7) == 2)
    test.page = 2
    precondition(test.visible == 48..<49 && test.pages == 3 && test.dates["2026-12-01"] == 24)
    test.importing = true
    test.total = 3
    test.progress = Value(["name":"Example.RAF","received":512,"size":1024,"rate":1.5])
    for scheme in [ColorScheme.light,.dark] {
        checkConnectionPanel(scheme)
        let grid = Session()
        grid.ready = true
        grid.phase = .gallery
        grid.scanning = true
        let initial = NSHostingView(rootView:Gallery(model:grid).frame(width:1280,height:900))
        initial.layoutSubtreeIfNeeded()
        let placeholders = Set(grid.gridIndices)
        precondition(placeholders.count == 24)
        grid.summary = Value(["count":814])
        precondition(grid.gridIndices == 0..<24 && placeholders.isDisjoint(with:grid.gridIndices))
        initial.layoutSubtreeIfNeeded()
        grid.selection = [0,1]
        if let cg = NSImage(named:"XE5")?.cgImage(forProposedRect:nil,context:nil,hints:nil) {
            for i in 0..<24 {
                grid.cache(Preview(name:"DSCF\(4715-i).RAF",photo:true,image:cg),at:i)
            }
        }
        grid.scanning = false
        initial.layoutSubtreeIfNeeded()
        precondition(grid.page == 0 && grid.gridIndices.allSatisfy { grid.thumbnail($0)?.image != nil })
        precondition(Receipt(count:1,size:100,seconds:3,folder:"").detail.hasSuffix(" · 3s"))
        for size in [CGSize(width:560,height:450),CGSize(width:760,height:540),CGSize(width:1280,height:900)] {
            for (panel,session) in [(AnyView(Gallery(model:grid)),grid), (AnyView(Connection(model:model)),model)] {
                let view = NSHostingView(rootView:VStack(spacing:0) {
                    panel
                    GalleryFooter(model:session)
                }.environment(\.colorScheme,scheme).frame(width:size.width,height:size.height))
                view.layoutSubtreeIfNeeded()
                precondition(view.fittingSize.width == size.width)
            }
        }
        for screen in [AnyView(Gallery(model:test)),AnyView(CameraTool(model:model,tool:.stats)),
                       AnyView(CameraTool(model:model,tool:.backups)),AnyView(NativeSettings(model:model)),AnyView(Connection(model:model))] {
            let view = NSHostingView(rootView:screen.environment(\.colorScheme,scheme).frame(width:760,height:540))
            view.layoutSubtreeIfNeeded()
            precondition(view.fittingSize.width > 0)
        }
    }
    print("Native bridge, selection and view layout passed")
    exit(0)
}

@MainActor private func checkConnectionPanel(_ scheme: ColorScheme) {
    let session = Session()
    session.ready = true
    session.diagnostics = true
    func layout() {
        let view = NSHostingView(rootView: Connection(model:session)
            .environment(\.colorScheme,scheme)
            .frame(width:740,height:460))
        view.layoutSubtreeIfNeeded()
        precondition(view.fittingSize.width == 740)
    }
    layout()
    session.phase = .connecting
    session.signal = Value(["DBM":-67])
    for compact in [true,false] {
        for wifi in [false,true] {
            let meters = HStack(spacing:10) {
                Meter(reading:session.signal,bluetooth:true,compact:compact)
                if wifi { Meter(reading:Value(["dbm":-55]),bluetooth:false,compact:compact) }
            }.fixedSize().environment(\.colorScheme,scheme)
            let renderer = ImageRenderer(content:meters)
            renderer.scale = 2
            guard let bitmap = renderer.cgImage else { fatalError("Signal meter rendering failed") }
            precondition(bitmap.height >= 28 && bitmap.width > 80)
        }
    }
    precondition(session.activeStep == 0 && !session.setupIssue)
    layout()
    func network(_ stage:String, busy:Bool) {
        session.radio = Value(["Network":"FUJIFILM-X-E5","Key":"example",
            "Link":"Bluetooth connected","Join":["Stage":stage,"Busy":busy] as [String:Any],
            "RAW":["Status":"RAW transfer acknowledged","Confirmed":true] as [String:Any]] as [String:Any])
    }
    let receipt = Receipt(count:2,size:2000,seconds:72,folder:"/tmp")
    precondition(receipt.title == "2 photos imported" && receipt.detail.hasSuffix("1m 12s"))
    network("scan",busy:true)
    precondition(session.detail == "Looking for your camera’s network…")
    network("address",busy:true)
    session.wifi = Value(["dbm":-55])
    precondition(session.activeStep == 1 && !session.showNetworkActions && !session.showGalleryAction && !session.waitingForUser)
    layout()
    network("manual",busy:false)
    precondition(session.setupIssue && session.showNetworkActions && session.showGalleryAction)
    layout()
    network("joined",busy:false)
    session.autoGallery = false
    precondition(session.activeStep == 2 && session.showGalleryAction && !session.showNetworkActions)
    layout()
    session.phase = .opening
    precondition(!session.showGalleryAction)
    layout()
    session.phase = .connecting
    session.galleryFailed = true
    precondition(session.setupIssue && session.showGalleryAction)
    session.galleryFailed = false
    session.manual = true
    session.autoJoin = false
    network("",busy:false)
    precondition(session.showNetworkActions && session.showGalleryAction)
    layout()
    session.radio = Value(["SetupFailed":true,"CanStart":true])
    precondition(session.activeStep == 1 && session.setupIssue)
    layout()
}

@MainActor private func checkGalleryWorker() async throws {
    let session = Session()
    session.summary = Value(["count": 160])
    let data = NSImage(named:"XE5")!.tiffRepresentation!
    let thumbnail = await Preview.decode(data, limit: 100)
    let image = try unwrapPreview(thumbnail)
    precondition(max(image.width, image.height) <= 100)
    let item = Preview(name:"test.RAF",photo:true,image:image)
    precondition(item.cost > 0)
    session.cache(item,at:0)
    let revision = session.tileUpdates[0].revision
    session.cache(item,at:1)
    precondition(session.tileUpdates[1].revision == 1)
    session.previews.removeValue(forKey:1)
    session.windowHidden = true
    precondition(session.progressInterval == 1000)
    session.stopped = true
    precondition(session.progressInterval == 100)
    session.stopped = false
    session.windowHidden = false
    precondition(session.progressInterval == 160)
    session.cache(item,at:24)
    session.cache(item,at:100)
    precondition(session.tileUpdates[0].revision == revision)
    session.trimPreviews(budget:2 * item.cost)
    precondition(session.thumbnail(100) == nil && session.thumbnail(24) != nil)
    session.underPressure = true
    session.trimPreviews()
    precondition(session.thumbnail(0) != nil && session.thumbnail(24) == nil)
    let wake = Task { await session.waitForGallery(10000) }
    while session.galleryWait == nil { await Task.yield() }
    let start = ContinuousClock.now
    session.page = 1
    await wake.value
    precondition(start.duration(to:.now) < .seconds(2))
    precondition(Value(["key":1]).matches(Value(["key":1])))
    precondition(!Value(["key":1]).matches(Value(["key":2])))
    print("Image decode, memory pressure, observation and idle wake passed")
}

private func unwrapPreview(_ image: CGImage?) throws -> CGImage {
    guard let image else { throw CameraError(message:"Thumbnail decode failed") }
    return image
}
