import SwiftUI

struct NativeSettings: View {
    @Bindable var model: Session
    @AppStorage("macSettingsSection") private var section = 0
    @Environment(\.openWindow) private var openWindow
    @State private var cameraAddress = "192.168.0.1"
    @State private var joinAutomatically = true
    @State private var usage = ""
    @State private var result = ""
    @State private var interval = Value()
    @State private var topic = "Bluetooth wake"
    @State private var snapshot = ""
    @State private var showing = false
    @State private var working = false
    @State private var clear = false
    let topics = ["Bluetooth wake","Wi-Fi connection","Gallery","Photo transfer","Camera stats","Backup & Restore"]

    func perform(_ operation: @escaping () async throws -> Void) {
        working = true
        result = ""
        Task {
            defer { working = false }
            do { try await operation() } catch { result = error.localizedDescription }
        }
    }
    func preference(_ key: String, _ path: ReferenceWritableKeyPath<Session,Bool>) -> Binding<Bool> {
        Binding(get:{ model[keyPath:path] },set:{ value in
            perform {
                _ = try await request("option",["Option":key,"Enabled":value])
                model[keyPath:path] = value
                if key == "diagnosticLogging" && !value { snapshot = ""; showing = false }
            }
        })
    }
    func readLog(_ view: Bool) {
        let kind = topic
        perform {
            let text: String
            switch kind {
            case "Camera stats": text = model.statsLog
            case "Backup & Restore": text = model.backupLog
            case "Wi-Fi connection": text = model.wifiLog
            default:
                let command = kind == "Gallery" ? "macGallery" : kind == "Photo transfer" ? "macPhoto" : "wakeReport"
                text = try await request(command).string
            }
            guard !text.isEmpty else { result = "No recorded report for this session."; return }
            if view { snapshot = text; showing = true }
            else { copyText(text); result = "Copied \(kind) log." }
        }
    }

    private var canStartManual: Bool {
        model.ready && model.phase == .idle && model.tool == nil && !interval["Running"].flag
    }

    private func startManual(existing: Bool) {
        guard canStartManual else { return }
        model.address = cameraAddress
        model.manual = true
        model.autoJoin = joinAutomatically
        let settingsWindow = NSApp.keyWindow
        openWindow(id:"FrameportMainWindow")
        settingsWindow?.performClose(nil)
        if existing { model.openGallery() } else { model.connect() }
    }

    var body: some View {
        VStack {
            TabView(selection:$section) {
                Tab("General",systemImage:"gearshape",value:0) {
                    Form {
                        Picker("Appearance",selection:Binding(get:{model.theme},set:{ value in
                            perform { _ = try await request("appearance",["Theme":value]); model.theme = value }
                        })) {
                            Text("System").tag("auto")
                            Text("Light").tag("light")
                            Text("Dark").tag("dark")
                        }.pickerStyle(.segmented)
                        Section("Connection") {
                            Toggle("Open the gallery automatically",isOn:preference("autoGallery",\.autoGallery))
                            Toggle("Return to previous Wi-Fi after disconnecting",isOn:preference("restore",\.restore))
                        }
                    }
                }
                Tab("Storage",systemImage:"internaldrive",value:1) {
                    Form {
                        Section("Import destination") {
                            Toggle("Organize by shooting date",isOn:preference("dateFolders",\.dateFolders))
                            Text("Year / YYYY-MM-DD. Undated photos stay in the destination folder.").font(.caption)
                            Text(model.folder).textSelection(.enabled)
                            HStack {
                                Button("Choose folder…") { model.destination("choose") }
                                Button("Show in Finder") { model.destination("show") }
                            }
                        }
                        Section("Thumbnail cache") {
                            LabeledContent("Stored on this Mac",value:usage)
                            Button("Clear thumbnails…") { clear = true }
                        }
                    }.disabled(model.importing).task {
                        while !Task.isCancelled {
                            if !model.importing, let v = try? await request("thumbUsage") { usage = bytes(v.int) + " of 128 MiB" }
                            await pause(3000)
                        }
                    }.confirmationDialog("Clear cached thumbnails?",isPresented:$clear) {
                        Button("Clear thumbnails",role:.destructive) {
                            perform { _ = try await request("clearThumbs"); usage = "0 B of 128 MiB" }
                        }
                    }
                }
                Tab("Advanced",systemImage:"slider.horizontal.3",value:2) {
                    Form {
                        Section("Diagnostics") {
                            DisclosureGroup("Manual connection") {
                                Text("For troubleshooting only. These options apply to one connection.").font(.caption)
                                Toggle("Join Wi-Fi automatically when ready",isOn:$joinAutomatically)
                                LabeledContent("Camera IP address") {
                                    TextField("192.168.0.1",text:$cameraAddress).textFieldStyle(.roundedBorder).frame(width:152)
                                }
                                HStack {
                                    Button("Find X-E5") { startManual(existing:false) }
                                    Button("Open existing Wi-Fi gallery") { startManual(existing:true) }
                                }
                            }.disabled(!canStartManual)
                            Toggle("Record diagnostics",isOn:preference("diagnosticLogging",\.diagnostics))
                            Text("Enable before connecting. Reports stay in memory until you quit.").font(.caption)
                            HStack {
                                Picker("Report",selection:$topic) {
                                    ForEach(topics,id:\.self) { Text($0) }
                                }.labelsHidden().accessibilityLabel("Report")
                                Button("View Log") { readLog(true) }
                                Button("Copy Log") { readLog(false) }
                            }.disabled(!model.diagnostics)
                        }
                        Section("Bluetooth interval test") {
                            Text("Switch off your paired X-E5. Frameport listens for 60 seconds without connecting.")
                            HStack {
                                Button(interval["Running"].flag ? "Cancel" : "Measure interval") {
                                    perform { interval = try await request(interval["Running"].flag ? "wakeCancel" : "wakeMeasure") }
                                }.disabled(model.phase != .idle || model.tool != nil)
                                Button("Copy interval log") { perform { _ = try await request("copyInterval"); result = "Interval log copied." } }.disabled(interval["Count"].int == 0 || interval["Running"].flag)
                            }
                            Text(interval["Result"].string).font(.caption).textSelection(.enabled)
                        }
                    }.task {
                        while !Task.isCancelled {
                            interval = (try? await request("intervalStatus")) ?? Value()
                            await pause(1000)
                        }
                    }
                }
            }.formStyle(.grouped).disabled(working)
            if !result.isEmpty { Text(result).padding(.bottom,8) }
        }.frame(width:570,height:475)
        .sheet(isPresented:$showing) {
            VStack {
                HStack {
                    Text(topic).bold()
                    Spacer()
                    Button("Copy") { copyText(snapshot) }
                    Button("Done") { showing = false }.keyboardShortcut(.cancelAction)
                }
                ScrollView { Text(snapshot).font(.body.monospaced()).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading) }
            }.padding().frame(width:660,height:450)
        }
    }
}
