import SwiftUI
import ImageIO

@Observable final class TileUpdate { var revision = 0 }

struct Preview {
    let name: String
    let photo: Bool
    let image: CGImage?
    var bytes: Int = 0
    var key = ""
    var cost: Int { image.map { $0.bytesPerRow * $0.height } ?? 0 }

    // Decode eagerly on the generic executor. Only immutable pixels cross
    // back to SwiftUI. The camera engine has already applied orientation.
    static func decode(_ data: Data?, limit: Int = 512) async -> CGImage? {
        guard !Task.isCancelled, let data, !data.isEmpty,
              let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let options: [CFString:Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceThumbnailMaxPixelSize: limit,
            kCGImageSourceCreateThumbnailWithTransform: limit > 1024,
            kCGImageSourceShouldCacheImmediately: true
        ]
        return CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary)
    }
}

extension Session {
    func thumbnail(_ index: Int) -> Preview? {
        _ = tileUpdates[index % 24].revision
        return previews[index]
    }

    // Protect visible and prefetched pages from eviction loops. Older pages
    // are expendable and still have a persistent, metadata-checked disk cache.
    func trimPreviews(budget: Int = 32 * 1024 * 1024) {
        let keep = visible.lowerBound..<min(count,visible.upperBound + (underPressure ? 0 : 24))
        var bytes = previews.values.reduce(0) { $0 + $1.cost }
        guard underPressure || previews.count > 120 || bytes > budget else { return }
        let center = visible.lowerBound + 12
        let candidates = previews.keys.filter { !keep.contains($0) }
            .sorted { abs($0-center) > abs($1-center) }
        for i in candidates {
            if !underPressure && previews.count <= 120 && bytes <= budget { break }
            bytes -= previews.removeValue(forKey:i)?.cost ?? 0
        }
    }

    func cache(_ item: Preview, at index: Int) {
        previews[index] = item
        trimPreviews()
        if visible.contains(index) { tileUpdates[index % 24].revision &+= 1 }
    }

    func watchMemory() {
        let source = DispatchSource.makeMemoryPressureSource(eventMask: [.normal,.warning,.critical], queue: .main)
        let id = generation
        source.setEventHandler { [weak self] in
            guard let self, self.generation == id, let current = self.pressureSource else { return }
            self.underPressure = !current.data.contains(.normal)
            self.trimPreviews()
        }
        pressureSource = source
        source.resume()
    }
}

struct GalleryCover: View {
    let imageData: Data?
    @State private var image: CGImage?
    var body: some View {
        Group {
            if let image {
                Image(decorative:image,scale:1).resizable().scaledToFit().frame(maxHeight:160)
            } else { Color.clear.frame(height:0) }
        }.task(id:imageData) {
            let result = await Preview.decode(imageData,limit:1024)
            if !Task.isCancelled { image = result }
        }
    }
}
