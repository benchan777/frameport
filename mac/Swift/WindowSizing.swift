import SwiftUI

struct WindowSizing: NSViewRepresentable {
    let gallery: Bool
    let model: Session
    func makeNSView(context: Context) -> Anchor {
        let anchor = Anchor()
        anchor.session = model
        return anchor
    }
    func updateNSView(_ view: Anchor, context: Context) { view.show(gallery) }

    static func fitted(_ size: NSSize, around frame: NSRect, in screen: NSRect) -> NSRect {
        let w = min(screen.width,max(560,size.width))
        let h = min(screen.height,max(540,size.height))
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
            show(target)
        }
        private func managed(_ w: NSWindow, _ screen: NSRect) -> Bool {
            let f = w.frame
            return w.styleMask.contains(.fullScreen) || w.isZoomed || w.isMiniaturized ||
                (abs(f.height-screen.height)<3 && (abs(f.minX-screen.minX)<3 || abs(f.maxX-screen.maxX)<3))
        }
        @objc private func resized(_ notification: Notification) {
            guard let w = window, let area = w.screen?.visibleFrame, let current, !managed(w,area) else { return }
            UserDefaults.standard.set(NSStringFromSize(w.frame.size),forKey:key(current))
        }
        func show(_ gallery: Bool) {
            target = gallery
            guard window != nil, current != gallery else { return }
            DispatchQueue.main.async { [weak self] in
                guard let self, self.target == gallery, self.current != gallery,
                      let w = self.window, let area = w.screen?.visibleFrame else { return }
                self.current = gallery
                guard !w.inLiveResize, !self.managed(w,area) else { return }
                let saved = UserDefaults.standard.string(forKey:self.key(gallery))
                let size = saved.map { NSSizeFromString($0) } ?? (gallery ? NSSize(width:1280,height:900) : NSSize(width:620,height:660))
                let next = WindowSizing.fitted(size,around:w.frame,in:area)
                w.setFrame(next,display:true,animate:w.isVisible && !NSWorkspace.shared.accessibilityDisplayShouldReduceMotion)
            }
        }
    }
}
