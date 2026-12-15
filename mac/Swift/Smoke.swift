import SwiftUI
@MainActor func smokeTest(_ model: Session) async throws {
    let prefs = try await request("preferences")
    precondition(prefs["version"].string == "0.50.0")
    _ = try await request("intervalStatus")
    _ = try await request("backupList")
    _ = try await request("radio")
    print("Native bridge ready")
    exit(0)
}
