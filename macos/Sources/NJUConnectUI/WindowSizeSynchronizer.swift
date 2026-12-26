import AppKit
import SwiftUI

/// Snapshot of every layout-driving state property on `DashboardView`.
/// Any change here triggers an immediate and runloop-coalesced AppKit window
/// content-size synchronization so `MenuBarExtra(.window)` never keeps a stale
/// oversized frame after conditional rows (such as `TrafficRow`) disappear.
struct PanelLayoutToken: Equatable {
    let scenario: DesignScenario
    let phase: DesignPhase
    let isReconfiguringCredentials: Bool
    let showsCredentialSetup: Bool
    let actionMessage: String?
    let serviceControlNotice: String?
    let canSubmitAuthenticationCode: Bool
}

/// Configures an `NSHostingView` so AppKit queries its SwiftUI intrinsic
/// content size directly whenever content grows or shrinks.
@MainActor
func configureIntrinsicHostingView<Content: View>(_ hostingView: NSHostingView<Content>) {
    if #available(macOS 13.0, *) {
        hostingView.sizingOptions = [.intrinsicContentSize]
    }
    hostingView.setContentHuggingPriority(.required, for: .vertical)
    hostingView.setContentCompressionResistancePriority(.required, for: .vertical)
}

/// Synchronizes the enclosing borderless menu-bar panel window's `contentSize`
/// with the root SwiftUI hierarchy's measured `fittingSize`.
///
/// `MenuBarExtra(.window)` hosts its content in an `NSStatusBarWindow` that
/// often fails to shrink vertically when a tall conditional section (~135pt
/// `TrafficRow`) is removed—especially if the disconnect happens while the
/// panel is closed in the background. Attaching this representable eliminates
/// the blank empty block at the bottom of the panel while keeping the top edge
/// pinned below the menu bar.
struct WindowSizeSynchronizer<Token: Equatable>: NSViewRepresentable {
    var width: CGFloat = 292
    let token: Token

    func makeNSView(context: Context) -> WindowSizeProbeView {
        let view = WindowSizeProbeView()
        view.targetWidth = width
        return view
    }

    func updateNSView(_ nsView: WindowSizeProbeView, context: Context) {
        nsView.targetWidth = width
        nsView.scheduleSynchronization(immediate: true)
    }
}

@MainActor
final class WindowSizeProbeView: NSView {
    var targetWidth: CGFloat = 292
    nonisolated(unsafe) private var windowObservers: [NSObjectProtocol] = []
    private var isSynchronizing = false
    private var hasPendingAsyncSync = false

    override var intrinsicContentSize: NSSize {
        NSSize(width: NSView.noIntrinsicMetric, height: NSView.noIntrinsicMetric)
    }

    override func hitTest(_ point: NSPoint) -> NSView? {
        nil
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        removeWindowObservers()
        guard let window else { return }

        let center = NotificationCenter.default
        let notifications: [Notification.Name] = [
            NSWindow.didBecomeKeyNotification,
            NSWindow.didExposeNotification,
        ]
        for name in notifications {
            let observer = center.addObserver(forName: name, object: window, queue: .main) { [weak self] _ in
                Task { @MainActor in
                    self?.scheduleSynchronization(immediate: true)
                }
            }
            windowObservers.append(observer)
        }
        scheduleSynchronization(immediate: true)
    }

    override func layout() {
        super.layout()
        scheduleSynchronization(immediate: false)
    }

    deinit {
        for observer in windowObservers {
            NotificationCenter.default.removeObserver(observer)
        }
    }

    func scheduleSynchronization(immediate: Bool) {
        if immediate {
            synchronizeWindowSize()
        }
        guard !hasPendingAsyncSync else { return }
        hasPendingAsyncSync = true
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.hasPendingAsyncSync = false
            self.synchronizeWindowSize()
        }
    }

    func synchronizeWindowSize() {
        guard !isSynchronizing,
              let window,
              Self.shouldSynchronize(window: window),
              let contentView = window.contentView
        else { return }

        let measurementView = findOutermostHostingView() ?? contentView
        measurementView.setContentHuggingPriority(.required, for: .vertical)
        measurementView.setContentCompressionResistancePriority(.required, for: .vertical)
        measurementView.invalidateIntrinsicContentSize()
        measurementView.needsLayout = true
        contentView.needsLayout = true
        contentView.layoutSubtreeIfNeeded()

        guard let measuredHeight = Self.measuredHeight(for: measurementView, fallback: contentView) else {
            return
        }

        let targetSize = CGSize(width: targetWidth, height: ceil(measuredHeight))
        let currentSize = window.contentRect(forFrameRect: window.frame).size
        guard abs(currentSize.width - targetSize.width) > 0.5
            || abs(currentSize.height - targetSize.height) > 0.5
        else { return }

        isSynchronizing = true
        defer { isSynchronizing = false }

        let topLeft = NSPoint(x: window.frame.minX, y: window.frame.maxY)
        window.setContentSize(targetSize)
        window.setFrameTopLeftPoint(topLeft)
    }

    private func findOutermostHostingView() -> NSView? {
        var candidate: NSView?
        var cursor: NSView? = self
        while let current = cursor {
            if NSStringFromClass(type(of: current)).contains("HostingView") {
                candidate = current
            }
            cursor = current.superview
        }
        return candidate
    }

    private static func measuredHeight(for view: NSView, fallback: NSView) -> CGFloat? {
        let fitting = view.fittingSize.height
        let intrinsic = view.intrinsicContentSize.height
        if intrinsic.isFinite, intrinsic > 10, fitting.isFinite, fitting > 10 {
            return min(intrinsic, fitting) > 10 ? intrinsic : fitting
        }
        if fitting.isFinite, fitting > 10 {
            return fitting
        }
        if intrinsic.isFinite, intrinsic > 10 {
            return intrinsic
        }
        let fallbackFitting = fallback.fittingSize.height
        if fallbackFitting.isFinite, fallbackFitting > 10 {
            return fallbackFitting
        }
        return nil
    }

    private static func shouldSynchronize(window: NSWindow) -> Bool {
        // Leave normal titled preview windows and NSPopover's arrow-managed
        // windows untouched; synchronize borderless status-bar / panel windows.
        if window.styleMask.contains(.titled) {
            return false
        }
        let className = NSStringFromClass(type(of: window))
        if className.contains("Popover") {
            return false
        }
        return true
    }

    private func removeWindowObservers() {
        for observer in windowObservers {
            NotificationCenter.default.removeObserver(observer)
        }
        windowObservers.removeAll()
    }
}
