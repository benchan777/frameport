import SwiftUI

struct PreviewTransform {
    var scale: CGFloat = 1
    var offset: CGSize = .zero

    func bounded(_ viewport: CGSize, aspect: CGFloat) -> CGSize {
        guard viewport.width > 0, viewport.height > 0, aspect > 0, scale > 1 else { return .zero }
        let height = min(viewport.height, viewport.width / aspect) * scale
        let x = max(0, (height * aspect - viewport.width) / 2)
        let y = max(0, (height - viewport.height) / 2)
        return CGSize(width: min(x, max(-x, offset.width)), height: min(y, max(-y, offset.height)))
    }

    // Coordinates are relative to the center of the fitted photo.
    mutating func zoom(_ factor: CGFloat, at point: CGPoint = .zero) {
        let next = min(8, max(1, scale * factor))
        let ratio = next / scale
        scale = next
        offset = next == 1 ? .zero : CGSize(
            width: point.x + (offset.width - point.x) * ratio,
            height: point.y + (offset.height - point.y) * ratio)
    }
}

struct PreviewCanvas: View {
    let photo: CGImage
    @Binding var transform: PreviewTransform

    var body: some View {
        GeometryReader { proxy in
            let aspect = CGFloat(photo.width) / CGFloat(photo.height)
            let size = proxy.size
            Image(decorative: photo, scale: 1).resizable().scaledToFit()
                .frame(width: size.width, height: size.height)
                .scaleEffect(transform.scale)
                .offset(transform.bounded(size, aspect: aspect))
                .overlay {
                    PreviewInput(zoomed: transform.scale > 1) { factor, point, delta in
                        var next = transform
                        next.offset = next.bounded(size, aspect: aspect)
                        next.zoom(factor, at: point)
                        next.offset.width += delta.width
                        next.offset.height += delta.height
                        next.offset = next.bounded(size, aspect: aspect)
                        transform = next
                    }
                }
                .onChange(of: transform.scale) { _, _ in
                    transform.offset = transform.bounded(size, aspect: aspect)
                }
                .onChange(of: size) { _, newSize in
                    transform.offset = transform.bounded(newSize, aspect: aspect)
                }
        }.clipped()
    }
}

// Handle input only over the image area, leaving the viewer toolbar alone.
private struct PreviewInput: NSViewRepresentable {
    let zoomed: Bool
    let change: (CGFloat, CGPoint, CGSize) -> Void

    func makeNSView(context: Context) -> Surface { Surface() }
    func updateNSView(_ view: Surface, context: Context) {
        view.change = change
        if view.zoomed != zoomed {
            view.zoomed = zoomed
            view.window?.invalidateCursorRects(for: view)
        }
    }

    final class Surface: NSView {
        var change: ((CGFloat, CGPoint, CGSize) -> Void)?
        var zoomed = false
        private var last: CGPoint?
        override var isFlipped: Bool { true }
        override var mouseDownCanMoveWindow: Bool { false }

        override func resetCursorRects() {
            if zoomed { addCursorRect(bounds, cursor: last == nil ? .openHand : .closedHand) }
        }
        private func zoom(_ event: NSEvent, by factor: CGFloat) {
            let p = convert(event.locationInWindow, from: nil)
            change?(factor, CGPoint(x: p.x - bounds.midX, y: p.y - bounds.midY), .zero)
        }
        override func scrollWheel(with event: NSEvent) {
            guard event.momentumPhase.isEmpty else { return }
            let delta = event.scrollingDeltaY * (event.hasPreciseScrollingDeltas ? 0.006 : 0.15)
            if delta != 0 { zoom(event, by: exp(min(0.5, max(-0.5, delta)))) }
        }
        override func magnify(with event: NSEvent) {
            zoom(event, by: 1 + event.magnification)
        }
        override func mouseDown(with event: NSEvent) {
            guard zoomed else { return }
            last = convert(event.locationInWindow, from: nil)
            window?.invalidateCursorRects(for: self)
        }
        override func mouseDragged(with event: NSEvent) {
            guard let previous = last, zoomed else { return }
            let p = convert(event.locationInWindow, from: nil)
            last = p
            change?(1, .zero, CGSize(width: p.x - previous.x, height: p.y - previous.y))
        }
        override func mouseUp(with event: NSEvent) {
            last = nil
            window?.invalidateCursorRects(for: self)
        }
    }
}
