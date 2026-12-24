import SwiftUI

enum Phase { case idle, connecting, opening, gallery, leaving }
enum Tool: String, Identifiable {
    case stats = "Camera stats", backups = "Backup & Restore"
    var id: String { rawValue }
}

@Observable @MainActor final class Session {
    var phase = Phase.idle
    var galleryFailed = false
    var manual = false
    var launchSent = false
    var autoJoin = true
    var address = "192.168.0.1"
    var radio = Value()
    var signal = Value()
    var wifi = Value()
    var summary = Value()
    var version = 0
    var removedSample = Value()
    var receipt: Receipt?
    var hideReceipt = false
    var suggestedSize = 186.0
    var currentPhoto: Int?
    var message = ""
    var problem = ""
    var folder = ""
    var theme = "auto"
    var autoGallery = true
    var dateFolders = false
    var format = "All"
    var rows: [Value]?
    var viewID = 0
    var checking = ""
    var localPaths = [Int:String]()
    var copyRevision = 0
    func invalidateCopies() {
        copyRevision += 1
        localPaths.removeAll()
        plan = nil
    }
    var plan: ImportPlan?
    var viewing: Int? { didSet { galleryWait?.cancel() } }
    @ObservationIgnored var checkTask: Task<Void,Never>?
    var restore = true
    var diagnostics = false
    var tool: Tool?
    var job = Value()
    var statsLog = ""
    var backupLog = ""
    var wifiLog = ""
    var stats = Value()
    @ObservationIgnored var galleryWait: Task<Void,Never>?
    @ObservationIgnored var pressureSource: DispatchSourceMemoryPressure?
    var windowHidden = false {
        didSet { if oldValue != windowHidden { updateMeters(); galleryWait?.cancel(); progressWait?.cancel() } }
    }
    var setupHeight: CGFloat = 0
    var closingGallery = false
    var restoring = false
    var page = 0 { didSet { if oldValue != page { galleryWait?.cancel() } } }
    var selection = Set<Int>()
    var anchor: Int?
    var base = Set<Int>()
    @ObservationIgnored var beforeClick: (index:Int, selection:Set<Int>, anchor:Int?, base:Set<Int>)?
    @ObservationIgnored var previews = [Int: Preview]()
    // One observable per position on a 24-item page, independent of library size.
    let tileUpdates = (0..<24).map { _ in TileUpdate() }
    var underPressure = false { didSet { galleryWait?.cancel() } }
    var observed = [String:Int]()
    var importing = false { didSet { galleryWait?.cancel() } }
    @ObservationIgnored var progressWait: Task<Void,Never>?
    var stopped = false { didSet { if stopped { progressWait?.cancel() } } }
    var progressInterval: Int { stopped ? 100 : (windowHidden ? 1000 : 160) }
    var token = 0
    var progress = Value()
    var done = 0
    var total = 0
    var recentPhotos: [(bytes:Int,seconds:Double)] = []
    var batch = PendingBatch()
    var savedBytes = 0
    var offline = false { didSet { if offline { galleryWait?.cancel() } } }
    var refresh = "" { didSet { galleryWait?.cancel() } }
    var scanning = false
    var generation = 0
    var sessionTask: Task<Void,Never>?
    var worker: Task<Void,Never>?
    var meters: Task<Void,Never>?
    var ready = false

    var origin: String {
        switch signal["Origin"].string {
        case "already on": return "Already on"
        case "sleep": return "Woke from sleep"
        case "implicit": return "Likely woke from standby"
        case "": return ""
        default: return "Woke from standby"
        }
    }
    var ip: String {
        let host = address.trimmingCharacters(in:.whitespacesAndNewlines)
        return host.isEmpty ? "192.168.0.1" : host
    }

    // Use the same address for subnet verification, readiness and gallery access.
    func joinArguments(epoch: Int) -> [String:Any] {
        ["Token":epoch, "IP":ip]
    }

    func joinCameraWiFi(epoch: Int) async throws {
        _ = try await request("joinWiFi", joinArguments(epoch:epoch))
    }

    func retryJoin() {
        let current = radio["Epoch"].int
        Task {
            do { try await joinCameraWiFi(epoch:current) }
            catch { fail(error) }
        }
    }
    var appearance: ColorScheme? { theme == "auto" ? nil : (theme == "dark" ? .dark : .light) }
    func load() async throws {
        let prefs = try await request("preferences")
        theme = prefs["theme"].string
        autoGallery = prefs["options"]["Gallery"].flag
        dateFolders = prefs["options"]["DateFolders"].flag
        restore = prefs["options"]["Restore"].flag
        diagnostics = prefs["options"]["Diagnostics"].flag
        folder = try await request("destination").string
        ready = true
    }

    func fail(_ error: Error) {
        problem = error.localizedDescription
        if (error as? CameraError)?.offline == true { offline = true }
    }

    func resetManualSetup() {
        manual = false
        autoJoin = true
        address = "192.168.0.1"
    }

    func connect() {
        guard phase == .idle, tool == nil else { return }
        generation += 1
        let id = generation
        galleryFailed = false
        phase = .connecting
        problem = ""
        receipt = nil
        message = "Looking for your X-E5…"
        let quick = !manual
        sessionTask = Task {
            var paired = false
            launchSent = false
            var epoch: Int?
            var probe = Date.distantPast
            do {
                _ = try await request("scan", ["Enabled": quick])
                while id == generation && phase == .connecting {
                    let r = try await request("radio")
                    let reading = windowHidden ? signal : try await request("wakeSignal")
                    guard id == generation, phase == .connecting else { return }
                    if !signal.matches(reading) { signal = reading }
                    if !radio.matches(r) { radio = r }
                    let join = r["Join"]
                    if diagnostics && !join["Log"].string.isEmpty { wifiLog = join["Log"].string }
                    message = join["Message"].string.isEmpty ? r["Message"].string : join["Message"].string
                    if quick && !paired && r["CanPair"].flag {
                        paired = true
                        _ = try await request("pair")
                    } else if quick && !launchSent && r["CanStart"].flag && !r["RAW"]["Pending"].flag {
                        launchSent = true
                        _ = try await request("autowifi")
                    } else if !r["Network"].string.isEmpty && !join["Busy"].flag {
                        let current = r["Epoch"].int
                        if epoch != current && autoJoin && join["Stage"].string.isEmpty {
                            epoch = current
                            try await joinCameraWiFi(epoch:current)
                        } else if autoGallery && Date() > probe {
                            probe = Date().addingTimeInterval(2.4)
                            var ok = join["Stage"].string == "joined"
                            if !ok { ok = try await request("manualReady", ["Token":current,"IP":ip]).flag }
                            if ok && id == generation && phase == .connecting { openGallery(); return }
                        }
                    }
                    await pause(350)
                }
            } catch { if id == generation { fail(error) } }
        }
    }

    func command(_ name: String) {
        Task {
            do { _ = try await request(name, ["Token":radio["Epoch"].int]) }
            catch { fail(error) }
        }
    }

    func openGallery() {
        guard phase == .connecting || phase == .idle else { return }
        galleryFailed = false
        phase = .opening
        sessionTask?.cancel()
        message = "Opening gallery… Check the camera for an approval prompt."
        problem = ""
        sessionTask = Task {
            do {
                let data = try await request("connect", ["IP":ip])
                summary = data
                version = data["version"].int
                guard !Task.isCancelled else { return }
                phase = .gallery
                message = ""
                offline = false
                startGallery()
            } catch {
                guard !Task.isCancelled else { return }
                galleryFailed = true
                phase = .connecting
                message = ""
                fail(error)
            }
        }
    }

    func leave() {
        guard !importing, phase == .connecting || phase == .opening || phase == .gallery else { return }
        phase = .leaving
        cancelCheck(); viewing = nil; plan = nil; invalidateCopies(); resetView()
        generation += 1
        sessionTask?.cancel()
        worker?.cancel()
        galleryWait?.cancel()
        pressureSource?.cancel()
        pressureSource = nil
        underPressure = false
        meters?.cancel()
        closingGallery = version != 0
        restoring = false
        message = "Closing camera session…"
        problem = ""
        Task {
            await sessionTask?.value
            if version != 0 {
                _ = try? await request("disconnect", ["Version":version])
                closingGallery = false
            }
            let observer = Task {
                while !Task.isCancelled {
                    let active = try? await request("restoringNetwork")
                    if Task.isCancelled { return }
                    if active?.flag == true { restoring = true; return }
                    await pause(250)
                }
            }
            defer { observer.cancel() }
            message = restore && joined ? "Disconnecting from camera Wi-Fi and restoring previous Wi-Fi…" : "Disconnecting from X-E5…"
            do {
                let status = try await request("stop").string
                message = status.isEmpty ? "Disconnected successfully" : status
            }
            catch { message = ""; fail(error) }
            galleryFailed = false
            radio = Value()
            wifi = Value()
            signal = Value()
            summary = Value()
            previews = [:]
            observed = [:]
            page = 0
            selection = []
            anchor = nil
            base = []
            beforeClick = nil
            refresh = ""
            scanning = false
            version = 0
            resetManualSetup()
            phase = .idle
        }
    }
}
