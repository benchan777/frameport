import SwiftUI
@main struct Frameport: App {
    init() { FPStart() }
    var body: some Scene {
        Window("Frameport", id: "main") {
            Text("Frameport").task {
                let result = try? await request("preferences")
                print(result?["version"].string ?? "failed")
                exit(result?["version"].string == "0.50.0" ? 0 : 1)
            }
        }
    }
}
