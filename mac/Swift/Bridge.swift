import SwiftUI

struct Value {
    let raw: Any
    init(_ raw: Any = NSNull()) { self.raw = raw }
    var fields: [String: Any] { raw as? [String: Any] ?? [:] }
    subscript(_ key: String) -> Value { Value(fields[key] ?? NSNull()) }
    var string: String { raw as? String ?? (raw as? NSNumber)?.stringValue ?? "" }
    var flag: Bool { raw as? Bool ?? false }
    var int: Int { raw as? Int ?? 0 }
    var array: [Value] { (raw as? [Any] ?? []).map(Value.init) }
}

struct CameraError: LocalizedError {
    let message: String
    var offline = false
    var errorDescription: String? { message }
}

func request(_ action: String, _ args: [String:Any] = [:]) async throws -> Value {
    var payload = args
    payload["Action"] = action
    let input = try JSONSerialization.data(withJSONObject: payload)
    return try await withCheckedThrowingContinuation { continuation in
        DispatchQueue.global(qos: .userInitiated).async {
            do {
                var bytes = Array(input) + [UInt8(0)]
                let ptr = bytes.withUnsafeMutableBytes { buffer in
                    FPRequest(buffer.baseAddress!.assumingMemoryBound(to: CChar.self))
                }
                guard let ptr else { throw CameraError(message: "Camera service unavailable") }
                defer { free(ptr) }
                let response = try JSONSerialization.jsonObject(with: Data(bytes: ptr, count: strlen(ptr)), options: .fragmentsAllowed)
                let result = Value(response)
                if !result["error"].string.isEmpty {
                    throw CameraError(message: result["error"].string, offline: result["offline"].flag)
                }
                continuation.resume(returning: result)
            } catch { continuation.resume(throwing: error) }
        }
    }
}

func pause(_ milliseconds: Int) async {
    try? await Task.sleep(for: .milliseconds(milliseconds))
}
func bytes(_ n: Int) -> String {
    ByteCountFormatter.string(fromByteCount: Int64(n), countStyle: .file)
}
func copyText(_ text: String) {
    NSPasteboard.general.clearContents()
    NSPasteboard.general.setString(text, forType: .string)
}
