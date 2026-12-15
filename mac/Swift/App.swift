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
                .frame(minWidth:740,minHeight:540)
                .task {
                    do {
                        try await model.load()
                        if CommandLine.arguments.contains("--smoke-test") { try await smokeTest(model) }
                    } catch {
                        model.fail(error)
                        if CommandLine.arguments.contains("--smoke-test") { print(error); exit(1) }
                    }
                }
        }.defaultSize(width:1024,height:716)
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
        }
    }
}

struct MainView: View {
    @Bindable var model: Session
    var body: some View {
        VStack(spacing:0) {
            if !model.problem.isEmpty {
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
                Connection(model:model)
            }
            Divider()
            HStack {
                Label(model.folder,systemImage:"folder").truncationMode(.middle).lineLimit(1).help(model.folder)
                Spacer()
                Button("Choose folder…") { model.destination("choose") }
                Button("Show in Finder") { model.destination("show") }
            }.foregroundStyle(.secondary).padding().disabled(model.importing)
        }
        .toolbar {
            ToolbarItem(placement:.principal) {
                HStack {
                    if model.phase == .gallery { Text(model.offline ? "X-E5 · Offline" : "X-E5 · Gallery connected") }
                    if !model.origin.isEmpty { Text(model.origin).foregroundStyle(.secondary) }
                    if model.signal["DBM"].int < 0 { Label("BT \(model.signal["DBM"].int) dBm",systemImage:"antenna.radiowaves.left.and.right") }
                    if model.wifi["dbm"].int < 0 { Label("\(model.wifi["dbm"].int) dBm",systemImage:"wifi").help(model.wifi["details"].string) }
                }.font(.callout.monospacedDigit()).labelStyle(.titleAndIcon)
            }
            if model.phase == .gallery {
                ToolbarItem { Button("Disconnect",action:model.leave).disabled(model.importing) }
            }
            ToolbarItem { SettingsLink { Label("Settings",systemImage:"gearshape") } }
        }
        .sheet(item:$model.tool) { tool in
            CameraTool(model:model,tool:tool).preferredColorScheme(model.appearance)
        }
    }
}

struct Connection: View {
    @Bindable var model: Session
    @State private var reveal = false
    @Environment(\.accessibilityReduceTransparency) var solid
    var body: some View {
        ScrollView {
            VStack(alignment:.leading,spacing:22) {
                HStack(spacing:24) {
                    if let camera = NSImage(named:"XE5") {
                        Image(nsImage:camera).resizable().scaledToFit().frame(width:188,height:120).shadow(color:.black.opacity(0.20),radius:10,y:6).accessibilityHidden(true)
                    }
                    VStack(alignment:.leading,spacing:6) {
                        Text("FUJIFILM   /   X-E5").font(.caption.monospaced()).tracking(2).foregroundStyle(.secondary)
                        Text("Import your photos").font(.largeTitle.bold())
                    }
                }
                VStack(alignment:.leading,spacing:18) {
                    Label("Connect over Bluetooth",systemImage:"antenna.radiowaves.left.and.right")
                    Label("Join camera Wi-Fi",systemImage:"wifi")
                    Label(model.autoGallery ? "Open the gallery automatically" : "Open the gallery", systemImage:"photo.on.rectangle")
                    if model.phase == .idle {
                        if model.manual {
                            Toggle("Join Wi-Fi automatically when ready",isOn:$model.autoJoin)
                            TextField("Camera IP address",text:$model.address).textFieldStyle(.roundedBorder)
                            Button("Open existing Wi-Fi gallery",action:model.openGallery)
                        }
                        Button(action:model.connect) {
                            Text(model.manual ? "Find X-E5" : "Connect to X-E5").frame(maxWidth:.infinity)
                        }.buttonStyle(.glassProminent).controlSize(.extraLarge).keyboardShortcut(.defaultAction)
                        Button(model.manual ? "Use automatic setup" : "Use manual steps") {
                            model.manual.toggle(); model.autoJoin = true
                        }.buttonStyle(.link).frame(maxWidth:.infinity)
                    } else {
                        setup
                    }
                    if !model.message.isEmpty {
                        HStack {
                            if model.phase != .idle && !model.radio["SetupFailed"].flag { ProgressView().controlSize(.small) }
                            Text(model.message).textSelection(.enabled)
                        }
                    }
                }.padding(24).background(Color(nsColor:.controlBackgroundColor),in:.rect(cornerRadius:22))
                if model.phase == .idle {
                    HStack {
                        ForEach([Tool.stats,.backups]) { tool in
                            Button { model.tool = tool } label: {
                                Label(tool.rawValue,systemImage:tool == .stats ? "chart.bar" : "archivebox").frame(maxWidth:.infinity)
                            }.controlSize(.large).buttonStyle(.glass)
                        }
                    }
                }
                DisclosureGroup("Connection tips") {
                    Text("For first pairing, turn on the X-E5, hold its Bluetooth button and choose Pairing. Confirm matching codes only. Disconnect XApp and keep the camera nearby.\n\nFrameport requests RAW transfer over Bluetooth before starting Wi-Fi. If Wi-Fi fails, join the camera network in System Settings and allow Local Network access.").foregroundStyle(.secondary).padding(.top,8)
                }
            }.frame(maxWidth:580).padding(32).frame(maxWidth:.infinity).disabled(!model.ready)
        }.background(solid ? Color(nsColor:.windowBackgroundColor) : Color.accentColor.opacity(0.035))
    }
    @ViewBuilder var setup: some View {
        let r = model.radio
        if model.phase == .connecting {
            if r["CanPair"].flag && model.manual { Button("Pair") { model.command("pair") } }
            if r["CanStart"].flag && (model.manual || model.launchSent) {
                HStack {
                    Button("Start and join Wi-Fi") { model.command("startwifi") }
                    Button("Alternate Wi-Fi start") { model.command("alternate") }
                }
            }
            if !r["Network"].string.isEmpty {
                Text(r["Network"].string).bold().textSelection(.enabled)
                if !r["Key"].string.isEmpty {
                    Toggle("Show password",isOn:$reveal)
                    if reveal { Text(r["Key"].string).monospaced().textSelection(.enabled) }
                }
                HStack {
                    Button("Retry automatic join") { model.command("joinWiFi") }
                    Button("Open gallery",action:model.openGallery).buttonStyle(.glassProminent)
                }.disabled(r["Join"]["Busy"].flag)
            }
            if !r["RAW"]["Status"].string.isEmpty { Text(r["RAW"]["Status"].string).foregroundStyle(.secondary) }
            HStack {
                Button("Stop",action:model.leave).keyboardShortcut(.cancelAction)
                if model.diagnostics { Button("Copy Bluetooth log") { model.command("copyWake") } }
            }
        }
    }
}

extension Session {
    func destination(_ op: String) {
        Task {
            do {
                let result = try await request(op)
                if op == "choose" { folder = result.string }
            } catch { fail(error) }
        }
    }
}
