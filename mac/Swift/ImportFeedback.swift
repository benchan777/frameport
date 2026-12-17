import SwiftUI
import UserNotifications

struct Receipt: Identifiable {
    let id = UUID()
    let count: Int
    let size: Int
    let seconds: Int
    let folder: String
    var title: String { count == 1 ? "1 photo imported" : "\(count) photos imported" }
    var detail: String { bytes(size) + " · " + (seconds < 60 ? "\(seconds)s" : "\(seconds / 60)m \(seconds % 60)s") }
}

extension Session {
    func finishedImport(since start: TimeInterval) {
        let elapsed = ProcessInfo.processInfo.systemUptime - start
        let result = Receipt(count:done,size:savedBytes,seconds:Int(elapsed.rounded()),folder:folder)
        receipt = result
        if !NSApp.isActive || windowHidden {
            let note = UNMutableNotificationContent()
            note.title = result.title
            note.body = result.detail
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier:result.id.uuidString,content:note,trigger:nil),withCompletionHandler:nil)
        }
    }

    func updateDock() {
        let fraction = Double(progress["received"].int) / Double(max(1,progress["size"].int))
        let percent = min(99,Int(100 * (Double(done) + min(1,fraction)) / Double(max(1,total))))
        let badge = "\(percent)%"
        if NSApp.dockTile.badgeLabel != badge { NSApp.dockTile.badgeLabel = badge }
    }
}

struct ImportReceipt: View {
    let model: Session
    let result: Receipt
    var body: some View {
        HStack {
            Image(systemName:"checkmark.circle.fill").foregroundStyle(.green)
            VStack(alignment:.leading) {
                Text(result.title).bold()
                Text(result.detail + " · " + result.folder).lineLimit(1).truncationMode(.middle).foregroundStyle(.secondary)
            }
            Spacer()
            Button("Show in Finder") { NSWorkspace.shared.open(URL(fileURLWithPath:result.folder,isDirectory:true)) }
            Button("Dismiss",systemImage:"xmark") { model.receipt = nil }.labelStyle(.iconOnly)
        }.padding(12).background(.regularMaterial,in:.rect(cornerRadius:14))
        .task(id:result.id) {
            do { try await Task.sleep(for:.seconds(9)) } catch { return }
            if model.receipt?.id == result.id {
                if model.phase == .gallery { model.hideReceipt = true }
                else { model.receipt = nil }
            }
        }
    }
}

struct StepTimer: View {
    @State private var start = Date()
    var body: some View {
        TimelineView(.periodic(from:start,by:1)) { time in
            let elapsed = Int(time.date.timeIntervalSince(start))
            if elapsed >= 10 { Text("\(elapsed)s").font(.caption.monospacedDigit()).foregroundStyle(.secondary) }
        }
    }
}
