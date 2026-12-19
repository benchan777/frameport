import SwiftUI

final class Lifecycle: NSObject, NSApplicationDelegate {
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        switch FPQuit() {
        case 1: return .terminateNow
        case 2: return .terminateLater
        default: return .terminateCancel
        }
    }
}

@main struct Frameport: App {
    @NSApplicationDelegateAdaptor(Lifecycle.self) var delegate
    @State private var model = Session()
    init() { FPStart() }
    var body: some Scene {
        Window("Frameport", id: "FrameportMainWindow") {
            MainView(model:model)
                .preferredColorScheme(model.appearance)
                .frame(minWidth:560,minHeight:450)
                .task {
                    do {
                        try await model.load()
                        if CommandLine.arguments.contains("--smoke-test") { try await smokeTest(model) }
                    } catch {
                        model.fail(error)
                        if CommandLine.arguments.contains("--smoke-test") { print(error); exit(1) }
                    }
                }
        }.defaultSize(width:620,height:520).windowToolbarStyle(.unifiedCompact)
        .commands {
            CommandGroup(after:.appInfo) {
                Link("Frameport on GitHub",destination:URL(string:"https://github.com/benchan777/frameport")!)
                Button("Open licenses") {
                    if let url = Bundle.main.url(forResource:"Notices",withExtension:"txt") { NSWorkspace.shared.open(url) }
                }
            }
        }
        Settings {
            NativeSettings(model:model).preferredColorScheme(model.appearance)
        }.windowResizability(.contentSize)
    }
}

struct MainView: View {
    @Bindable var model: Session
    var body: some View {
        VStack(spacing:0) {
            if !model.problem.isEmpty && model.phase != .connecting {
                HStack {
                    Label(model.problem,systemImage:"exclamationmark.triangle").textSelection(.enabled)
                    Spacer()
                    Button("Dismiss") { model.problem = "" }
                }.padding().background(.quaternary)
            }
            if model.phase == .gallery {
                if model.offline { Text("Connection lost. Disconnect and reconnect to resume.").foregroundStyle(.orange) }
                if !model.message.isEmpty && !model.importing { Text(model.message).lineLimit(2).textSelection(.enabled) }
                Gallery(model:model)
            } else {
                Connection(model:model).transition(.opacity)
            }
            Divider()
            GalleryFooter(model:model)
        }
        .animation(NSWorkspace.shared.accessibilityDisplayShouldReduceMotion ? nil : .easeOut(duration:0.18),value:model.phase == .leaving)
        .disabled(model.viewing != nil)
        .overlay { if model.viewing != nil { PhotoViewer(model:model) } }
        .background(WindowSizing(gallery:model.phase == .gallery, model:model))
        .toolbar {
            if model.phase == .gallery {
                ToolbarItem(placement:.primaryAction) {
                    HStack(spacing:10) {
                        if model.offline { Text("Offline") }
                        else {
                            Meter(reading:model.signal,bluetooth:true,compact:true,context:model.origin)
                            Meter(reading:model.wifi,bluetooth:false,compact:true,context:[model.radio["Network"].string,model.radio["RAW"]["Status"].string].filter { !$0.isEmpty }.joined(separator:"\n"))
                        }
                        Button("Disconnect",action:model.leave).disabled(model.importing)
                    }.controlSize(.small).padding(.horizontal,4)
                }
            }
            ToolbarItem { SettingsLink { Label("Settings",systemImage:"gearshape") } }
        }
        .sheet(item:$model.tool) { tool in
            CameraTool(model:model,tool:tool).preferredColorScheme(model.appearance)
        }
    }
}

extension Session {
    func destination(_ op: String) {
        Task {
            do {
                let result = try await request(op)
                if op == "choose" { folder = result.string; invalidateCopies() }
            } catch { fail(error) }
        }
    }
}
