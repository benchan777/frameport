import SwiftUI

struct NativeSettings: View {
    @Bindable var model: Session
    @AppStorage("macSettingsSection") private var section = 0
    @Environment(\.openWindow) private var openWindow
    @State private var cameraAddress = "192.168.0.1"
    @State private var joinAutomatically = true
    @State private var cacheBytes: Int?
    @State private var intervalExpanded = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    static func contentHeight(_ section: Int) -> CGFloat {
        switch section {
        case 0: return 322
        case 1: return 462
        default: return 410
        }
    }
    @State private var result = ""
    @State private var interval = Value()
    @State private var topic = "Bluetooth wake"
    @State private var snapshot = ""
    @State private var reportTitle = ""
    @State private var showing = false
    @State private var confirmProbe = false
    @State private var probeSession = -1
    private var probeUnavailable: Bool {
        working || model.phase != .gallery || model.offline || model.importing || !model.checking.isEmpty || model.visible.isEmpty
    }
    @State private var working = false
    @State private var clearHistory = false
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
    private func compareHandles(remember: Bool) {
        let session = model.version
        let sample = model.selection.first.map { model.source($0) } ?? -1
        perform {
            reportTitle = remember ? "Remember photo" : "Read-only handle comparison"
            do {
                snapshot = try await request(remember ? "macRememberHandle" : "macCompareHandles", ["Version":session,"Index":sample]).string
            } catch {
                if model.version == session && (error as? CameraError)?.offline == true {
                    model.offline = true
                }
                snapshot = error.localizedDescription
            }
            showing = true
        }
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
            if view { reportTitle = kind; snapshot = text; showing = true }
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
                        Section("About") {
                            LabeledContent("Frameport",value:Bundle.main.object(forInfoDictionaryKey:"CFBundleShortVersionString") as? String ?? "")
                            Button("Open-source licenses") {
                                if let url = Bundle.main.url(forResource:"Notices",withExtension:"txt") { NSWorkspace.shared.open(url) }
                            }
                        }
                    }
                }
                Tab("Storage",systemImage:"internaldrive",value:1) {
                    Form {
                        Section("Import destination") {
                            Toggle("Organize by shooting date",isOn:preference("dateFolders",\.dateFolders))
                            Text("Year / YYYY-MM-DD. Undated photos stay in the destination folder.").font(.caption)
                            FolderPath(folder:model.folder).frame(height:24).help(model.folder)
                            HStack {
                                Button("Choose folder…") { model.destination("choose") }
                                Button("Show in Finder") { model.destination("show") }
                            }
                        }
                        Section("Import history") {
                            Text("Checkmarks indicate copies in this folder.").font(.caption)
                            Button("Clear import history…") { clearHistory = true }
                                .confirmationDialog("Clear import history for all destinations?",isPresented:$clearHistory,titleVisibility:.visible) {
                                    Button("Clear history",role:.destructive) {
                                        perform { _ = try await request("clearHistory"); model.invalidateCopies() }
                                    }
                                } message: { Text("No photos will be deleted.") }
                        }.disabled(!model.checking.isEmpty)
                        Section("Thumbnail cache") {
                            VStack(alignment:.leading,spacing:6) {
                                LabeledContent("Stored on this Mac",value:cacheBytes.map { String(format:"%.1f of 128 MiB",Double($0)/1048576) } ?? "Measuring…")
                                ProgressView(value:min(1,Double(cacheBytes ?? 0)/134217728))
                                    .controlSize(.small).accessibilityLabel("Thumbnail cache usage")
                            }
                            Button("Clear thumbnails…") { clear = true }
                        }
                    }.disabled(model.importing).task {
                        while !Task.isCancelled {
                            if !model.importing, let v = try? await request("thumbUsage") { cacheBytes = v.int }
                            await pause(3000)
                        }
                    }.confirmationDialog("Clear cached thumbnails?",isPresented:$clear) {
                        Button("Clear thumbnails",role:.destructive) {
                            perform { _ = try await request("clearThumbs"); cacheBytes = 0 }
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
                            if model.diagnostics {
                            HStack {
                                Picker("Report",selection:$topic) {
                                    ForEach(topics,id:\.self) { Text($0) }
                                }.labelsHidden().accessibilityLabel("Report")
                                Button("View Log") { readLog(true) }
                                Button("Copy Log") { readLog(false) }
                            }
                            }
                        }
                        Section("Wi-Fi deletion support") {
                            HStack {
                                Text("Check storage access and protection for the first selected photo or the first photo on this page. No files will be changed.")
                                    .font(.caption)
                                Spacer()
                                Button("Check support") {
                                    let session = model.version
                                    let sample = (model.selection.min() ?? model.visible.first).map { model.source($0) } ?? -1
                                    perform {
                                        reportTitle = "Wi-Fi deletion support"
                                        do {
                                            snapshot = try await request("macDeletionCheck", ["Version":session,"Index":sample]).string
                                        } catch {
                                            if model.version == session && (error as? CameraError)?.offline == true {
                                                model.offline = true
                                            }
                                            snapshot = "Inconclusive. \(error.localizedDescription)"
                                        }
                                        snapshot += "\n\nRead-only check. No deletion was attempted. Actual permission to delete remains untested."
                                        showing = true
                                    }
                                }.disabled(model.phase != .gallery || model.offline || model.importing || !model.checking.isEmpty)
                            }
                            VStack(alignment:.leading,spacing:8) {
                                Text("Read-only handle comparison").bold()
                                Text("Check a gap and the next handle. Optionally remember one selected photo before removing it on the camera. Reconnect with the same card without quitting Frameport.").font(.caption)
                                HStack {
                                    Button("Compare handles") { compareHandles(remember:false) }
                                        .disabled(probeUnavailable)
                                    Button("Remember selected photo") { compareHandles(remember:true) }
                                        .disabled(probeUnavailable || model.selection.count != 1)
                                }
                            }
                        }
                        Section("Manually removed photo · active diagnostic") {
                            RemovedPhotoTest(model:model, blocked:probeUnavailable) { action, args in
                                let session = model.version
                                perform {
                                    reportTitle = "Removed photo diagnostic"
                                    do {
                                        let reply = try await request(action,args)
                                        if action == "macPrepareRemoved" {
                                            model.removedSample = reply
                                            snapshot = "Verified " + reply["photo"].string + ". Disconnect without quitting Frameport. Manually delete only this disposable photo on the camera, then reconnect with the same card and review the test."
                                        } else {
                                            snapshot = reply.string
                                            if model.version == session { model.refresh = "refreshGallery" }
                                        }
                                    } catch {
                                        if model.version == session && (error as? CameraError)?.offline == true { model.offline = true }
                                        snapshot = error.localizedDescription
                                    }
                                    showing = true
                                }
                            }
                        }
                        Section("Active diagnostic") {
                            HStack {
                                Text("Compares a real photo with the test handle. Busy metadata reads retry twice. Use only a spare card with disposable photos.").font(.caption)
                                Spacer()
                                Button("Test invalid handle…") {
                                    probeSession = model.version
                                    confirmProbe = true
                                }.disabled(probeUnavailable)
                                .alert("Send a real DeleteObject command?", isPresented:$confirmProbe) {
                                    Button("Cancel", role:.cancel) {}
                                    Button("Run test", role:.destructive) {
                                        let session = probeSession
                                        guard !probeUnavailable, session == model.version else {
                                            result = "Gallery changed. Test cancelled."
                                            return
                                        }
                                        perform {
                                            reportTitle = "Invalid-handle test"
                                            do {
                                                snapshot = try await request("macInvalidHandleProbe", ["Version":session,"Enabled":true]).string
                                            } catch {
                                                if model.version == session && (error as? CameraError)?.offline == true {
                                                    model.offline = true
                                                }
                                                snapshot = error.localizedDescription
                                            }
                                            showing = true
                                        }
                                    }
                                } message: {
                                    Text("Frameport reads a real photo’s metadata for comparison. It sends one DeleteObject request only for the test handle and only after the X-E5 rejects it as invalid. Unexpected firmware behavior could delete photos. Continue only with a spare card containing disposable photos.")
                                }
                            }
                            if model.phase != .gallery || model.offline {
                                Text("Connect to the X-E5 and open the gallery first.").font(.caption)
                            }
                        }
                        Section {
                          DisclosureGroup("Bluetooth interval test",isExpanded:$intervalExpanded) {
                            Text("Switch off your paired X-E5. Frameport listens for 60 seconds without connecting.")
                            HStack {
                                Button(interval["Running"].flag ? "Cancel" : "Measure interval") {
                                    perform { interval = try await request(interval["Running"].flag ? "wakeCancel" : "wakeMeasure") }
                                }.disabled(model.phase != .idle || model.tool != nil)
                                Button("Copy interval log") { perform { _ = try await request("copyInterval"); result = "Interval log copied." } }.disabled(interval["Count"].int == 0 || interval["Running"].flag)
                            }
                            if !interval["Result"].string.isEmpty {
                                Text(interval["Result"].string).font(.caption).textSelection(.enabled)
                            }
                          }
                        }
                    }.task(id:intervalExpanded) {
                        while !Task.isCancelled {
                            interval = (try? await request("intervalStatus")) ?? Value()
                            if !intervalExpanded && !interval["Running"].flag { break }
                            await pause(1000)
                        }
                    }
                }
            }.formStyle(.grouped).disabled(working)
            if !result.isEmpty { Text(result).padding(.bottom,8) }
        }.frame(width:570,height:Self.contentHeight(section))
        .animation(reduceMotion ? nil : .easeInOut(duration:0.2),value:section)
        .onChange(of:section) { result = "" }
        .sheet(isPresented:$showing) {
            VStack {
                HStack {
                    Text(reportTitle).bold()
                    Spacer()
                    Button("Copy") { copyText(snapshot) }
                    Button("Done") { showing = false }.keyboardShortcut(.cancelAction)
                }
                ScrollView { Text(snapshot).font(.body.monospaced()).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading) }
            }.padding().frame(width:660,height:450)
        }
    }
}

private struct FolderPath: NSViewRepresentable {
    let folder: String
    func makeNSView(context: Context) -> NSPathControl {
        let control = NSPathControl()
        control.pathStyle = .standard
        control.isEditable = false
        control.setContentCompressionResistancePriority(.defaultLow,for:.horizontal)
        control.setAccessibilityLabel("Import destination")
        return control
    }
    func updateNSView(_ control: NSPathControl, context: Context) {
        let url = folder.isEmpty ? nil : URL(fileURLWithPath:folder,isDirectory:true)
        if control.url != url { control.url = url }
    }
}

private struct RemovedPhotoTest: View {
    @Bindable var model: Session
    let blocked: Bool
    let submit: (String, [String:Any]) -> Void
    @State private var reviewing = false
    @State private var disposable = false
    @State private var removed = false
    @State private var session = -1
    private var sample: Value { model.removedSample }
    private var token: Int { sample["token"].int }
    private var selected: Int? {
        guard model.selection.count == 1, let i = model.selection.first, model.files(i).count == 1 else { return nil }
        return model.source(i)
    }
    var body: some View {
        VStack(alignment:.leading,spacing:8) {
            Text("Use a dedicated spare card with at least two disposable photos. Select one unpaired photo and prepare before deleting it manually.").font(.caption)
            if token > 0 { Text("Prepared " + sample["photo"].string).font(.callout) }
            HStack {
                Button("Prepare sample") {
                    guard let i = selected else { return }
                    model.removedSample = Value()
                    submit("macPrepareRemoved",["Version":model.version,"Index":i])
                }.disabled(blocked || selected == nil)
                Button("Review test…") {
                    session = model.version
                    disposable = false
                    removed = false
                    reviewing = true
                }.disabled(blocked || token == 0 || model.version <= token)
            }
        }
        .sheet(isPresented:$reviewing) {
            VStack(alignment:.leading,spacing:14) {
                Text("Send one real DeleteObject command?").font(.headline)
                Text(sample["photo"].string).monospaced()
                Text("Three Device Busy replies do not prove the handle is invalid. Firmware could delete other photos. Frameport cannot verify the physical card. The command will never retry.")
                Toggle("This is the same X-E5 and dedicated spare card with only disposable photos.",isOn:$disposable)
                Toggle("I manually deleted only the photo named above on the camera.",isOn:$removed)
                HStack {
                    Spacer()
                    Button("Cancel") { reviewing = false }.keyboardShortcut(.cancelAction)
                    Button("Run active test",role:.destructive) {
                        guard disposable, removed, !blocked, model.version == session, token > 0, session > token else { return }
                        let baseline = token
                        reviewing = false
                        model.removedSample = Value()
                        submit("macRunRemoved",["Version":session,"Token":baseline,"Enabled":true,"Option":"same-spare-disposable"])
                    }.disabled(!disposable || !removed || blocked || model.version != session)
                }
            }.padding(22).frame(width:490).fixedSize(horizontal:false,vertical:true)
        }
    }
}
