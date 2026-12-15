import SwiftUI

struct Value {
    let raw: Any
    let imageData: Data?
    init(_ raw: Any = NSNull(), imageData: Data? = nil) {
        self.raw = raw
        self.imageData = imageData
    }
    func matches(_ other: Value) -> Bool {
        imageData == other.imageData && (raw as? NSObject)?.isEqual(other.raw) == true
    }
    var fields: [String: Any] { raw as? [String: Any] ?? [:] }
    subscript(_ key: String) -> Value { Value(fields[key] ?? NSNull()) }
    var string: String { raw as? String ?? (raw as? NSNumber)?.stringValue ?? "" }
    var flag: Bool { raw as? Bool ?? false }
    var int: Int { raw as? Int ?? 0 }
    var array: [Value] { (raw as? [Any] ?? []).map { Value($0) } }
}

struct CameraError: LocalizedError {
    let message: String
    var offline = false
    var errorDescription: String? { message }
}

func request(_ action: String, _ args: [String:Any] = [:]) async throws -> Value {
    var payload = args
    payload["Action"] = action
    return try await withCheckedThrowingContinuation { continuation in
        DispatchQueue.global(qos: .userInitiated).async {
            do {
                var bytes = try JSONSerialization.data(withJSONObject: payload)
                bytes.append(0)
                var image: UnsafeMutablePointer<UInt8>?
                var length: CInt = 0
                let ptr = bytes.withUnsafeMutableBytes { buffer in
                    FPRequest(buffer.baseAddress!.assumingMemoryBound(to: CChar.self), &image, &length)
                }
                let data = image.map { Data(bytesNoCopy: $0, count: Int(length), deallocator: .free) }
                guard let ptr else { throw CameraError(message: "Camera service unavailable") }
                let response = try JSONSerialization.jsonObject(with: Data(bytesNoCopy: ptr, count: strlen(ptr), deallocator: .free), options: .fragmentsAllowed)
                let result = Value(response, imageData: data)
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
