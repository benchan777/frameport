import SwiftUI

// Exercise the native bridge on a clean runner without scanning or touching a camera.
@MainActor func smokeTest(_ model: Session) async throws {
    let prefs = try await request("preferences")
    precondition(prefs["version"].string == "0.50.0")
    for op in ["intervalStatus","wakeSignal","backupList","radio","destination","thumbUsage","backupStatus"] {
        _ = try await request(op)
    }
    do {
        _ = try await request("backupConfirm",["Ticket":"expired"])
        preconditionFailure("Accepted a stale confirmation")
    } catch let error as CameraError { precondition(error.message.contains("expired")) }
    precondition(NSImage(named:"XE5") != nil, "Missing camera art")
    let test = Session()
    test.summary = Value(["count":49,"dates":["2026-12-01":24]])
    test.select(2,shift:false)
    test.select(7,shift:true)
    precondition(test.selection == Set(2...7))
    test.select(4,shift:true)
    precondition(test.selection == Set(2...4))
    let cancelled = Value(["stopped":true,"offline":true])
    precondition(!test.completePhoto(cancelled,index:2) && test.done == 0 && test.selection.contains(2) && test.offline)
    test.stopped = false
    test.offline = false
    precondition(test.completePhoto(Value(["name":"sample.RAF","size":100]),index:2) && test.done == 1 && !test.selection.contains(2))
    test.page = 2
    precondition(test.visible == 48..<49 && test.pages == 3 && test.dates["2026-12-01"] == 24)
    test.importing = true
    test.total = 3
    test.progress = Value(["name":"Example.RAF","received":512,"size":1024,"rate":1.5])
    for scheme in [ColorScheme.light,.dark] {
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
