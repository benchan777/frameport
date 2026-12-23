import SwiftUI

// Draw the Bluetooth glyph at the same optical height as the Wi-Fi symbol.
private struct BluetoothGlyph: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path()
        let points: [(CGFloat,CGFloat)] = [(2,4),(10,12),(6,16),(6,0),(10,4),(2,12)]
        for (i,point) in points.enumerated() {
            let p = CGPoint(x:rect.minX + point.0 * rect.width / 12, y:rect.minY + point.1 * rect.height / 16)
            if i == 0 { path.move(to:p) } else { path.addLine(to:p) }
        }
        return path
    }
}

struct Meter: View {
    let reading: Value
    let bluetooth: Bool
    var compact = false
    var context = ""
    @State private var showingDetails = false

    static func quality(_ dbm:Int, bluetooth:Bool) -> String {
        if dbm >= (bluetooth ? -65 : -60) { return "Strong" }
        if dbm >= (bluetooth ? -80 : -72) { return "Good" }
        return "Weak"
    }
    var body: some View {
        let dbm = reading[bluetooth ? "DBM" : "dbm"].int
        let name = bluetooth ? "Bluetooth" : "Wi-Fi"
        if dbm < 0 && dbm > -127 {
            let quality = Self.quality(dbm,bluetooth:bluetooth)
            let weak = quality == "Weak"
            Button { showingDetails.toggle() } label: {
            HStack(spacing:5) {
                Group {
                    if bluetooth {
                        BluetoothGlyph().stroke(style:StrokeStyle(lineWidth:compact ? 1.2 : 1.3,lineCap:.round,lineJoin:.round))
                            .frame(width:compact ? 10 : 12,height:compact ? 10 : 12)
                            .frame(width:compact ? 12 : 14,height:compact ? 14 : 16)

                    } else {
                        Image(systemName:"wifi").font(.system(size:compact ? 12 : 14,weight:.medium))
                    }
                }.frame(width:compact ? 15 : 17).foregroundStyle(weak ? Color.orange : Color.primary)
                Text("\(dbm) dBm").monospacedDigit().foregroundStyle(weak ? Color.orange : Color.secondary)
            }
            .font(compact ? .caption : .callout).fixedSize()
            .contentShape(Rectangle())
            }.buttonStyle(.plain)
            .popover(isPresented:$showingDetails) {
                VStack(alignment:.leading,spacing:8) {
                    Text("X-E5 · \(name)").font(.headline)
                    Text("\(quality) · \(dbm) dBm").monospacedDigit()
                    if !context.isEmpty { Text(context) }
                    if !reading["details"].string.isEmpty { Text(reading["details"].string) }
                    Text("Readings closer to zero indicate a stronger signal.").font(.caption).foregroundStyle(.secondary)
                }.fixedSize(horizontal:false,vertical:true).frame(width:240,alignment:.leading).padding()
            }
            .accessibilityElement(children:.ignore)
            .accessibilityLabel("\(name) signal strength")
            .accessibilityValue("\(quality) · \(dbm) dBm")
            .help("\(name) · \(quality) signal · Click for details")
        }
    }
}

extension Session {
    var hasNetwork: Bool { !radio["Network"].string.isEmpty }
    var joined: Bool { radio["Join"]["Stage"].string == "joined" }
    var setupIssue: Bool {
        phase == .connecting && (galleryFailed || !problem.isEmpty || radio["SetupFailed"].flag ||
            radio["Join"]["Stage"].string == "manual" ||
            (!hasNetwork && radio["Link"].string == "Bluetooth disconnected"))
    }
    var showNetworkActions: Bool {
        phase == .connecting && hasNetwork && !radio["Join"]["Busy"].flag &&
            (setupIssue || (manual && !autoJoin && !joined))
    }
    var showGalleryAction: Bool {
        phase == .connecting && (galleryFailed || showNetworkActions || (joined && !autoGallery))
    }
    var activeStep: Int {
        if phase == .opening || galleryFailed || joined { return 2 }
        if hasNetwork || radio["CanStart"].flag || launchSent || (manual && radio["Link"].string == "Bluetooth connected" && !radio["RAW"]["Status"].string.isEmpty) { return 1 }
        return 0
    }
    var waitingForUser: Bool {
        setupIssue || showGalleryAction || (manual && (radio["CanPair"].flag || radio["CanStart"].flag))
    }
    var detail: String {
        if !problem.isEmpty { return problem }
        if phase == .opening { return "Check your X-E5 for an approval prompt." }
        if setupIssue { return message }
        if joined { return autoGallery ? "Preparing the gallery…" : "Open the gallery when you’re ready." }
        if radio["Join"]["Stage"].string == "address" { return "Finishing Wi-Fi setup…" }
        if showNetworkActions { return "Join this network in System Settings, then open the gallery." }
        if radio["CanStart"].flag { return manual ? "Start Wi-Fi on your X-E5." : "Starting camera Wi-Fi…" }
        if radio["CanPair"].flag { return "Confirm only matching codes on both devices." }
        if activeStep == 1 && !manual {
            switch radio["Join"]["Stage"].string {
            case "associate": return "Joining " + radio["Network"].string + "…"
            case "scan","cache": return "Looking for your camera’s network…"
            default: return hasNetwork ? "Finishing Wi-Fi setup…" : "Starting camera Wi-Fi…"
            }
        }
        return message
    }
}

struct Connection: View {
    @Bindable var model: Session
    @State private var reveal = false
    @Environment(\.accessibilityReduceTransparency) private var solid

    var body: some View {
        ScrollView {
            VStack(alignment:.leading,spacing:16) {
                HStack(spacing:24) {
                    if let camera = NSImage(named:"XE5") {
                        Image(nsImage:camera).resizable().scaledToFit().frame(width:178,height:110)
                            .shadow(color:.black.opacity(0.18),radius:9,y:5).accessibilityHidden(true)
                    }
                    VStack(alignment:.leading,spacing:6) {
                        Text("FUJIFILM   /   X-E5").font(.caption.monospaced()).tracking(2).foregroundStyle(.secondary)
                        Text("Import your photos").font(.largeTitle.bold())
                    }
                }.frame(maxWidth:.infinity,alignment:.leading)
                VStack(alignment:.leading,spacing:14) {
                    if model.phase == .idle { start }
                    else if model.phase == .leaving {
                        VStack(alignment:.leading,spacing:18) {
                            if model.version != 0 {
                                if model.closingGallery { ProgressView("Closing gallery…") }
                                else { Label("Gallery closed",systemImage:"checkmark.circle.fill") }
                            }
                            if !model.closingGallery {
                                if model.restoring {
                                    Label("Camera session ended",systemImage:"checkmark.circle.fill")
                                    ProgressView("Restoring previous Wi-Fi…")
                                } else { ProgressView("Releasing camera connection…") }
                            }
                        }.frame(maxWidth:.infinity,minHeight:160,alignment:.leading)
                    } else { steps }
                }
                .padding(22).frame(maxWidth:.infinity,alignment:.leading)
                .background {
                    RoundedRectangle(cornerRadius:22).fill(.regularMaterial)
                    if solid { RoundedRectangle(cornerRadius:22).fill(Color(nsColor:.controlBackgroundColor)) }
                }
                .overlay { RoundedRectangle(cornerRadius:22).strokeBorder(.primary.opacity(0.09)) }
                if model.phase == .idle {
                    if let result = model.receipt { ImportReceipt(model:model,result:result) }
                    HStack(spacing:12) {
                        ForEach([Tool.stats,.backups]) { tool in
                            Button { model.tool = tool } label: {
                                Label(tool.rawValue,systemImage:tool == .stats ? "chart.bar" : "archivebox")
                                    .frame(maxWidth:.infinity,minHeight:26)
                            }.controlSize(.large).buttonStyle(.glass)
                        }
                    }
                }
                DisclosureGroup("Connection tips") {
                    Text("For first pairing, turn on the X-E5, hold its Bluetooth button and choose Pairing. Confirm matching codes only. Disconnect XApp and keep the camera nearby.\n\nFrameport requests RAW transfer over Bluetooth before starting Wi-Fi. If Wi-Fi fails, join the camera network in System Settings and allow Local Network access.")
                        .foregroundStyle(.secondary).padding(.top,8).fixedSize(horizontal:false,vertical:true)
                }.padding(.horizontal,8)
            }.frame(width:510).padding(.vertical,20).frame(maxWidth:.infinity).disabled(!model.ready)
                .onGeometryChange(for: CGFloat.self) { ceil($0.size.height) } action: { model.setupHeight = $0 }
        }
        .background(Color.accentColor.opacity(solid ? 0 : 0.035))
        .onChange(of:model.phase) { reveal = false }
        .task(id:model.windowHidden ? nil : model.radio["Epoch"].int) {
            guard !model.windowHidden else { return }
            model.wifi = Value()
            while !Task.isCancelled && model.hasNetwork && (model.phase == .connecting || model.phase == .opening) {
                let reading = try? await request("macSetupSignal",["Token":model.radio["Epoch"].int])
                guard !Task.isCancelled, model.phase != .gallery else { return }
                let value = reading ?? Value()
                if !model.wifi.matches(value) { model.wifi = value }
                await pause(2500)
            }
        }
    }

    @ViewBuilder var start: some View {
        Text("Connect over Bluetooth, then join camera Wi-Fi to browse and import originals.")
            .foregroundStyle(.secondary).fixedSize(horizontal:false,vertical:true)
        Button(action:model.connect) {
            Text("Connect to X-E5").fontWeight(.semibold).frame(maxWidth:.infinity)
        }.buttonStyle(.glassProminent).controlSize(.extraLarge).keyboardShortcut(.defaultAction)
        if !model.message.isEmpty { Text(model.message).font(.callout).foregroundStyle(.secondary) }
    }

    @ViewBuilder var steps: some View {
        VStack(spacing:0) {
            row(0,"antenna.radiowaves.left.and.right","Connect over Bluetooth","Connecting over Bluetooth","Bluetooth connected")
            row(1,"wifi","Join camera Wi-Fi","Joining camera Wi-Fi","Camera Wi-Fi connected")
            row(2,"photo.on.rectangle",model.autoGallery ? "Open gallery automatically" : "Open gallery",
                model.phase == .opening ? "Opening gallery" : "Open gallery","Gallery connected")
        }
        Divider()
        DisclosureGroup("Connection diagnostics") {
            Text(model.message).textSelection(.enabled)
            let raw = model.radio["RAW"]
            if !raw["Status"].string.isEmpty {
                if raw["Confirmed"].flag && !raw["AlreadyOn"].flag {
                    Label("RAW transfer enabled",systemImage:"checkmark.circle").foregroundStyle(.secondary)
                } else { Text(raw["Status"].string).foregroundStyle(.secondary) }
            }
            if model.diagnostics {
                Button("Copy Bluetooth log") { model.command("copyWake") }.controlSize(.small)
            }
        }.font(.callout)
        HStack { Spacer()
            Button("Cancel",action:model.leave).keyboardShortcut(.cancelAction).controlSize(.large)
        }.font(.callout)
    }

    func row(_ index: Int,_ icon: String,_ future: String,_ current: String,_ done: String) -> some View {
        let active = model.activeStep == index
        let complete = model.activeStep > index
        let skipped = index == 0 && model.manual && !model.hasNetwork && model.activeStep == 2
        let title = skipped ? "Bluetooth skipped" : complete ? done : active ? current : future
        return HStack(alignment:.top,spacing:12) {
            ZStack {
                if skipped { Image(systemName:"minus.circle").foregroundStyle(.secondary) }
                else if complete { Image(systemName:"checkmark.circle.fill").foregroundStyle(Color.accentColor) }
                else if active && model.setupIssue { Image(systemName:"exclamationmark.circle.fill").foregroundStyle(.orange) }
                else if active && !model.waitingForUser { ProgressView().controlSize(.small).tint(Color.accentColor) }
                else { Image(systemName:icon).foregroundStyle(active ? Color.accentColor : .secondary) }
            }.font(.title3).frame(width:24,height:24).accessibilityHidden(true)
            VStack(alignment:.leading,spacing:5) {
                HStack {
                    Text(title).font(.system(size:15,weight:.semibold)).foregroundStyle(active || complete ? Color.primary : Color.secondary)
                    Spacer()
                    if active && !model.waitingForUser { StepTimer().id(index) }
                    if index == 0 && !skipped { Meter(reading:model.signal,bluetooth:true) }
                    if index == 1 && model.hasNetwork { Meter(reading:model.wifi,bluetooth:false) }
                }.frame(minHeight:24)
                if index == 0 && complete && !model.origin.isEmpty { Text(model.origin).foregroundStyle(.secondary) }
                if index == 1 && model.hasNetwork {
                    Text(model.radio["Network"].string).foregroundStyle(.secondary).textSelection(.enabled)
                }
                if active {
                    if !model.detail.isEmpty {
                        Text(model.detail).foregroundStyle(.secondary).fixedSize(horizontal:false,vertical:true).textSelection(.enabled)
                    }
                    actions
                }
            }.padding(.bottom,index == 2 ? 0 : 12)
        }.frame(maxWidth:.infinity,minHeight:index == 2 ? 40 : 72,alignment:.topLeading)
        .overlay(alignment:.leading) {
            if index < 2 { Rectangle().fill(complete ? Color.accentColor : Color.secondary.opacity(0.3)).frame(width:2).padding(.top,29).padding(.bottom,5).padding(.leading,11) }
        }
        .accessibilityElement(children:.contain)
    }

    @ViewBuilder var actions: some View {
        if model.phase == .connecting {
            if model.radio["CanPair"].flag && model.manual { Button("Pair") { model.command("pair") } }
            if model.radio["CanStart"].flag && (model.manual || model.setupIssue) {
                HStack {
                    Button(model.autoJoin ? "Start and join Wi-Fi" : "Start Wi-Fi") { model.command("startwifi") }
                    Button("Alternate Wi-Fi start") { model.command("alternate") }
                }
            }
            if model.showNetworkActions && !model.radio["Key"].string.isEmpty {
                Toggle("Show password",isOn:$reveal)
                if reveal { Text(model.radio["Key"].string).monospaced().textSelection(.enabled) }
            }
            HStack {
                if model.showNetworkActions && !model.galleryFailed {
                    Button("Retry automatic join") { model.retryJoin() }
                    Button("Wi-Fi Settings…") {
                        if let url = URL(string:"x-apple.systempreferences:com.apple.Wi-Fi-Settings.extension") {
                            NSWorkspace.shared.open(url)
                        }
                    }
                }
                if model.showGalleryAction {
                    Button(model.galleryFailed ? "Retry gallery" : "Open gallery",action:model.openGallery).buttonStyle(.glassProminent)
                }
            }
        }
    }
}
