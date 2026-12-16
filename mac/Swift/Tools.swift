import SwiftUI

struct CameraTool: View {
    @Bindable var model: Session
    let tool: Tool
    @Environment(\.dismiss) private var dismiss
    @State private var library = Value()
    @State private var name = ""
    @State private var selected = Value()
    @State private var prompt = ""
    @State private var notice = ""
    @State private var busy = false
    @State private var details = ""
    @State private var expanded = Set<String>()
    private let groups = ["Counters","Dates","Device","Logging"]

    func reload() async throws {
        if tool == .backups { library = try await request("backupList") }
    }

    func run(_ action: String, _ args: [String:Any] = [:]) {
        guard !busy else { return }
        busy = true
        details = ""
        notice = ""
        model.job = Value()
        Task {
            defer { busy = false }
            do {
                let result = try await request(action,args)
                if ["backupCreate","backupPrepare","cameraStats"].contains(action) {
                    repeat {
                        let state = try await request("backupStatus")
                        model.job = state
                        if model.diagnostics {
                            if state["Stats"].flag { model.statsLog = state["Log"].string }
                            else { model.backupLog = state["Log"].string }
                        }
                        if !state["Report"].fields.isEmpty { model.stats = state["Report"] }
                        if !state["Busy"].flag { break }
                        await pause(250)
                    } while true
                    notice = model.job["Message"].string
                } else if action == "cameraReportDetails" {
                    details = result["Vital"].string + "\n" + result["Bluetooth"].fields.keys.sorted().map {
                        "\($0) · \(result["Bluetooth"][$0].string)"
                    }.joined(separator:"\n")
                } else if result.raw is String { notice = result.string }
                try await reload()
            } catch { notice = error.localizedDescription }
        }
    }

    func respond(_ action: String) {
        let ticket = model.job["Ticket"].string
        Task {
            do { _ = try await request(action,["Ticket":ticket]) }
            catch { notice = error.localizedDescription }
        }
    }

    var body: some View {
        VStack(alignment:.leading,spacing:16) {
            HStack {
                Text(tool.rawValue).font(.title.bold())
                Spacer()
                Button("Done") { dismiss() }.keyboardShortcut(.cancelAction).disabled(busy)
            }
            Text("X-E5 · Bluetooth only. Close XApp and exit camera menus. Frameport can wake a remembered X-E5.").foregroundStyle(.secondary)
            if !notice.isEmpty { Text(notice).textSelection(.enabled) }
            if busy { transfer }
            ScrollView {
                VStack(alignment:.leading,spacing:14) {
                    if tool == .stats { report } else { backups }
                }.frame(maxWidth:.infinity,alignment:.leading).padding(4).disabled(busy)
            }
            if busy && canCancel {
                HStack { Spacer(); Button("Cancel") { respond("backupStop") } }
            }
        }.padding(24).frame(width:600,height:500).interactiveDismissDisabled(busy)
        .task { do { try await reload() } catch { notice = error.localizedDescription } }
        .alert(prompt,isPresented:Binding(get:{ !prompt.isEmpty },set:{ if !$0 { prompt = "" } })) {
            if prompt == "Delete backup?" {
                Button("Delete",role:.destructive) { run("backupDelete",["ID":selected["ID"].string]) }
            } else if prompt == "Restore settings?" {
                Button("Prepare restore") { run("backupPrepare",["ID":selected["ID"].string]) }
            } else {
                TextField("Backup name",text:$name)
                Button(prompt == "Rename backup" ? "Rename" : "Back up now") {
                    run(selected["ID"].string.isEmpty ? "backupCreate" : "backupRename",["ID":selected["ID"].string,"Name":name])
                }.disabled(name.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty)
            }
            Button("Cancel",role:.cancel) {}
        } message: {
            if prompt == "Restore settings?" {
                Text("Frameport will save the current settings before asking you to confirm restoring “\(selected["Name"].string)”. Only restore trusted files.")
            } else { Text(selected["Name"].string) }
        }
    }

    private var canCancel: Bool {
        let stage = model.job["Stage"].string
        guard model.job["Busy"].flag else { return false }
        return stage == "Connecting" || (model.job["Stats"].flag && stage != "Finishing camera stats" && stage != "Reading device information")
    }

    var transfer: some View {
        let s = model.job
        let n = s["Bytes"].int, total = s["Total"].int
        return VStack(alignment:.leading,spacing:8) {
            Text([s["Stage"].string,s["Name"].string].filter { !$0.isEmpty }.joined(separator:" · ")).bold()
            Text(s["Message"].string)
            if s["Confirm"].flag {
                HStack {
                    Button("Cancel restore") { respond("backupCancel") }
                    Button("Replace camera settings",role:.destructive) { respond("backupConfirm") }
                }
            } else if total > 0 {
                ProgressView(value:Double(n),total:Double(total))
                Text("\(bytes(n)) of \(bytes(total)) · \(100*n/total)%")
            } else {
                ProgressView().progressViewStyle(.linear)
                if n > 0 { Text("\(bytes(n)) received") }
            }
        }.frame(maxWidth:.infinity,alignment:.leading).padding().background(Color(nsColor:.controlBackgroundColor),in:.rect(cornerRadius:14))
    }

    @ViewBuilder var backups: some View {
        HStack {
            Button("Back up now") {
                name = "X-E5 " + Date().formatted()
                selected = Value()
                prompt = "New backup"
            }.buttonStyle(.glassProminent)
            Button("Import…") { run("macImport") }
            Button("Show in Finder") { run("backupFolder") }
        }
        if library["Unreadable"].int > 0 { Text("\(library["Unreadable"].int) unreadable backups").foregroundStyle(.orange) }
        if library["Items"].array.isEmpty { Text("No saved backups").foregroundStyle(.secondary) }
        ForEach(library["Items"].array,id:\.identifier) { item in
            Divider()
            HStack {
                VStack(alignment:.leading) {
                    Text(item["Name"].string).bold()
                    Text("\(item["Date"].string.prefix(10)) · Firmware \(item["Firmware"].string) · \(bytes(item["Size"].int))").foregroundStyle(.secondary)
                    if item["Reverified"].flag { Text("Verified from compressed backup") }
                    if !item["Unverified"].string.isEmpty { Text(item["Unverified"].string).foregroundStyle(.orange) }
                }
                Spacer()
                Button("Restore") { selected = item; prompt = "Restore settings?" }.disabled(!item["Unverified"].string.isEmpty)
                Menu {
                    Button("Rename…") { selected = item; name = item["Name"].string; prompt = "Rename backup" }
                    Button("Export…") { run("macExport",["ID":item.identifier]) }
                    Button("Delete…",role:.destructive) { selected = item; prompt = "Delete backup?" }
                } label: { Label("Backup actions",systemImage:"ellipsis.circle") }.menuStyle(.borderlessButton).fixedSize()
            }
        }
    }

    @ViewBuilder var report: some View {
        let stats = model.stats
        Button("Read from camera") { run("cameraStats") }.buttonStyle(.glassProminent)
        if !stats.fields.isEmpty {
            Text(["Firmware \(stats["Firmware"].string)", stats["Lens"].string].filter { !$0.isEmpty }.joined(separator:" · "))
            Text(CameraReading.timestamp(stats["ReadAt"].string)).font(.caption).foregroundStyle(.secondary)
            let counts = stats["Counters"]
            ForEach(["total_shot_count","rear_curtain_shutter_count","electronic_shutter_count","lens_attachment_count"],id:\.self) { key in
                if !counts[key].string.isEmpty {
                    LabeledContent(CameraReading.label(key),value:counts[key].int.formatted())
                }
            }
            Button(expanded.count == groups.count ? "Collapse all" : "Expand all") {
                expanded = expanded.count == groups.count ? [] : Set(groups)
            }
            ForEach(groups,id:\.self) { key in
                DisclosureGroup(key,isExpanded:Binding(get:{ expanded.contains(key) },set:{ if $0 { expanded.insert(key) } else { expanded.remove(key) } })) {
                    ForEach(stats[key].fields.keys.sorted(),id:\.self) { field in
                        LabeledContent(CameraReading.label(field),value:CameraReading.formatted(field,stats[key][field].string,group:key))
                    }
                }
            }
            Text("The full report may contain serial numbers and error logs.").foregroundStyle(.secondary)
            Button(details.isEmpty ? "Reveal full report" : "Hide full report") {
                if details.isEmpty { run("cameraReportDetails",["ID":stats["ReadAt"].string]) } else { details = "" }
            }
            if !details.isEmpty { Text(details).textSelection(.enabled).font(.caption.monospaced()) }
        }
    }
}

extension Value { var identifier: String { self["ID"].string } }
