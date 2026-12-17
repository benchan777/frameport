import SwiftUI

struct WindowSizing: NSViewRepresentable {
    let gallery: Bool
    let model: Session
    func makeNSView(context: Context) -> Anchor {
        let anchor = Anchor()
        anchor.session = model
        return anchor
    }
    func updateNSView(_ view: Anchor, context: Context) { view.show(gallery, content: gallery ? 0 : model.setupHeight) }

    static func fitted(_ size: NSSize, around frame: NSRect, in screen: NSRect) -> NSRect {
        let w = min(screen.width,max(560,size.width))
        let h = min(screen.height,max(490,size.height))
        return NSRect(x:max(screen.minX,min(screen.maxX-w,round(frame.midX-w/2))),
                      y:max(screen.minY,min(screen.maxY-h,round(frame.midY-h/2))),width:w,height:h)
    }

    final class Anchor: NSView {
        weak var session: Session?
        @objc private func visibility(_ note: Notification) { updateVisibility() }
        private func updateVisibility() {
            guard let window else { return }
            session?.windowHidden = window.isMiniaturized || !window.occlusionState.contains(.visible)
        }
        private var target = false
        private var contentHeight: CGFloat = 0
        private var baseline: NSSize?
        private var pending: Task<Void,Never>?
        private var current: Bool?
        private func key(_ gallery: Bool) -> String { gallery ? "GalleryWindowSize" : "SetupWindowSize" }
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            NotificationCenter.default.removeObserver(self)
            guard let window else { return }
            NotificationCenter.default.addObserver(self,selector:#selector(resized(_:)),name:NSWindow.didEndLiveResizeNotification,object:window)
            for name in [NSWindow.didMiniaturizeNotification, NSWindow.didDeminiaturizeNotification, NSWindow.didChangeOcclusionStateNotification] {
                NotificationCenter.default.addObserver(self,selector:#selector(visibility(_:)),name:name,object:window)
            }
            DispatchQueue.main.async { [weak self] in
                self?.updateVisibility()
            }
            show(target,content:contentHeight)
        }
        private func managed(_ w: NSWindow, _ screen: NSRect) -> Bool {
            let f = w.frame
            return w.styleMask.contains(.fullScreen) || w.isZoomed || w.isMiniaturized ||
                (abs(f.height-screen.height)<3 && (abs(f.minX-screen.minX)<3 || abs(f.maxX-screen.maxX)<3))
        }
        @objc private func resized(_ notification: Notification) {
            guard let w = window, let area = w.screen?.visibleFrame, let current, !managed(w,area) else { return }
            baseline = w.frame.size
            UserDefaults.standard.set(NSStringFromSize(w.frame.size),forKey:key(current))
        }
        func show(_ gallery: Bool, content: CGFloat) {
            let changed = target != gallery || contentHeight != content
            target = gallery
            contentHeight = content
            guard window != nil, current != gallery || changed else { return }
            pending?.cancel()
            pending = Task { @MainActor [weak self] in
                if self?.current == gallery { try? await Task.sleep(for:.milliseconds(80)) }
                guard !Task.isCancelled, let self, let w = self.window,
                      let area = w.screen?.visibleFrame else { return }
                let switching = self.current != gallery
                self.current = gallery
                guard !w.inLiveResize, !self.managed(w,area) else { return }
                if switching || self.baseline == nil {
                    let saved = UserDefaults.standard.string(forKey:self.key(gallery))
                    self.baseline = saved.map { NSSizeFromString($0) } ?? (gallery ? NSSize(width:1280,height:900) : NSSize(width:620,height:520))
                }
                guard var size = self.baseline else { return }
                if !gallery {
                    size.height = max(size.height, content + 48 + w.frame.height - w.contentLayoutRect.height)
                }
                var next = WindowSizing.fitted(size,around:w.frame,in:area)
                if !switching { next.origin.y = max(area.minY, w.frame.maxY - next.height) }
                guard abs(next.height-w.frame.height)>1 || abs(next.width-w.frame.width)>1 else { return }
                w.setFrame(next,display:true,animate:w.isVisible && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion)
            }
        }
    }
}
