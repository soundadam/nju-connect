import AppKit
import Foundation
import SwiftUI
import XCTest
@testable import nju_connect_ui

final class ForcedDisconnectAndSparklineTests: XCTestCase {
    @MainActor
    private final class FakeController: NJUConnectControlling {
        var onUnexpectedDisconnect: (@MainActor @Sendable (NJUConnectBackendError?) -> Void)?
        var snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: true,
            state: "connected",
            socksListen: "127.0.0.1:1081",
            traffic: NJUConnectTrafficSnapshot(
                uploadBytes: 1_000,
                downloadBytes: 2_000,
                activeConnections: 2,
                sampledAtUnixMilli: 1_000
            ),
            profile: "community-utls"
        )
        var statusMonitorCompletion: NJUConnectStatusCompletion?
        var connectError: NJUConnectBackendError?
        var connectedBackends: [NJUConnectBackend] = []
        var disconnectCalls = 0
        var forgetSessionCalls = 0

        func readStatus(completion: @escaping NJUConnectStatusCompletion) {
            completion(.success(snapshot))
        }

        func startStatusMonitoring(completion: @escaping NJUConnectStatusCompletion) {
            statusMonitorCompletion = completion
            completion(.success(snapshot))
        }

        func stopStatusMonitoring() {
            statusMonitorCompletion = nil
        }

        func loadBackendCatalog(completion: @escaping NJUConnectCatalogCompletion) {
            completion(nil)
        }

        func saveConfiguration(
            backend: NJUConnectBackend,
            server: String,
            account: String,
            password: String,
            completion: @escaping NJUConnectActionCompletion
        ) {
            completion(.success(()))
        }

        func connect(
            backend: NJUConnectBackend,
            verificationRequested: @escaping @MainActor @Sendable () -> Void,
            completion: @escaping NJUConnectActionCompletion
        ) {
            connectedBackends.append(backend)
            if let connectError {
                completion(.failure(connectError))
                return
            }
            snapshot = NJUConnectRuntimeSnapshot(
                configured: true,
                running: true,
                state: "connected",
                socksListen: "127.0.0.1:1081",
                traffic: NJUConnectTrafficSnapshot(
                    uploadBytes: 0,
                    downloadBytes: 0,
                    activeConnections: 0,
                    sampledAtUnixMilli: 10_000
                ),
                profile: backend == .aTrust ? "atrust-tcp" : "community-utls"
            )
            completion(.success(()))
        }

        func submitVerificationCode(_ code: String) -> Bool { !code.isEmpty }

        func disconnect(completion: @escaping NJUConnectActionCompletion) {
            disconnectCalls += 1
            snapshot = NJUConnectRuntimeSnapshot(
                configured: true,
                running: false,
                state: "stopped",
                socksListen: "",
                traffic: nil
            )
            completion(.success(()))
        }

        func forgetSession(completion: @escaping NJUConnectActionCompletion) {
            forgetSessionCalls += 1
            completion(.success(()))
        }
    }

    @MainActor
    func testMetricSparklineZeroOneAndMultipleSamplesPlotFullWidth() {
        let box = CGSize(width: 268, height: 42)

        let empty = MetricSparkline(samples: [], color: .brand, filled: true, minimum: 0, maximum: 1_000)
        XCTAssertTrue(empty.plottedPoints(in: box).isEmpty)

        let single = MetricSparkline(samples: [500], color: .brand, filled: true, minimum: 0, maximum: 1_000)
        let singlePoints = single.plottedPoints(in: box)
        XCTAssertEqual(singlePoints.count, 2, "A single sample must plot two horizontal endpoints so stroke and fill render immediately.")
        XCTAssertEqual(singlePoints[0].x, 0, accuracy: 0.001)
        XCTAssertEqual(singlePoints[1].x, 268, accuracy: 0.001)
        XCTAssertEqual(singlePoints[0].y, 21, accuracy: 0.001)
        XCTAssertEqual(singlePoints[1].y, 21, accuracy: 0.001)

        let multi = MetricSparkline(samples: [0, 500, 1_000], color: .brand, filled: false, minimum: 0, maximum: 1_000)
        let multiPoints = multi.plottedPoints(in: box)
        XCTAssertEqual(multiPoints.count, 3)
        XCTAssertEqual(multiPoints[0], CGPoint(x: 0, y: 42))
        XCTAssertEqual(multiPoints[1], CGPoint(x: 134, y: 21))
        XCTAssertEqual(multiPoints[2], CGPoint(x: 268, y: 0))
    }

    func testSessionExpiryAndCredentialRejectionClassification() {
        let sessionExpiryMessages = [
            "aTrust transport: saved aTrust session has expired",
            "ErrSessionExpired: client cookie rejected",
            "VPN session expired; sign in again",
            "Gateway asked user to re-authenticate",
            "authentication expired",
        ]
        for message in sessionExpiryMessages {
            XCTAssertTrue(DesignModel.isSessionExpiryFailure(message), message)
            XCTAssertTrue(DesignModel.isCredentialFailure(message), message)
        }

        XCTAssertTrue(DesignModel.isCredentialFailure("credential_rejected: wrong password"))
        XCTAssertFalse(DesignModel.isSessionExpiryFailure("credential_rejected: wrong password"))
        XCTAssertTrue(DesignModel.isCredentialFailure("no saved VPN password"))

        let transportMessages = [
            "native transport: runtime_stopped",
            "aTrust transport: aTrust tunnel closed",
            "dial tcp 114.212.1.1:443: i/o timeout",
            "open credential: permission denied",
        ]
        for message in transportMessages {
            XCTAssertFalse(DesignModel.isSessionExpiryFailure(message), message)
            XCTAssertFalse(DesignModel.isCredentialFailure(message), message)
        }
    }

    @MainActor
    func testEasyConnectForcedBackgroundDropShowsUnexpectedDisconnectRecoveryInsteadOfSilentOff() {
        let controller = FakeController()
        let model = DesignModel(controller: controller)
        model.setTrafficMonitoringActive(true)

        controller.snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: true,
            state: "connected",
            socksListen: "127.0.0.1:1081",
            traffic: NJUConnectTrafficSnapshot(
                uploadBytes: 3_000,
                downloadBytes: 9_000,
                activeConnections: 3,
                sampledAtUnixMilli: 2_000
            ),
            profile: "community-utls"
        )
        controller.statusMonitorCompletion?(.success(controller.snapshot))
        XCTAssertEqual(model.scenario, .connected)
        XCTAssertEqual(model.downloadRateSamples, [7_000])

        // Simulate forced logout / remote drop without user clicking Off.
        controller.snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: false,
            state: "stopped",
            socksListen: "",
            traffic: nil
        )
        controller.statusMonitorCompletion?(.success(controller.snapshot))

        XCTAssertEqual(model.scenario, .transportFailed)
        XCTAssertEqual(model.phase, .degraded)
        XCTAssertFalse(model.isServiceEnabled, "Segmented switch must reflect Off after forced disconnect.")
        XCTAssertEqual(model.retryDetail, "Session disconnected unexpectedly.")
        XCTAssertEqual(model.retryTitle, "Retry")
        XCTAssertEqual(model.statusDetail, "")
        XCTAssertTrue(model.downloadRateSamples.isEmpty)
        XCTAssertTrue(model.uploadRateSamples.isEmpty)

        // Subsequent background polls while stopped must not overwrite the degraded recovery state.
        model.refreshRuntimeStatus()
        XCTAssertEqual(model.scenario, .transportFailed)
        XCTAssertEqual(model.retryDetail, "Session disconnected unexpectedly.")

        // One-click Retry reconnects cleanly.
        model.retry()
        XCTAssertEqual(controller.connectedBackends, [.easyConnect])
        XCTAssertEqual(model.scenario, .connected)
        XCTAssertTrue(model.isServiceEnabled)
    }

    @MainActor
    func testATrustForegroundUnexpectedExitAndSessionExpiryUpgradeToCredentialRecovery() {
        let controller = FakeController()
        controller.snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: true,
            state: "connected",
            socksListen: "127.0.0.1:1081",
            traffic: nil,
            profile: "atrust-tcp"
        )
        let model = DesignModel(controller: controller)
        XCTAssertEqual(model.backend, .aTrust)
        XCTAssertEqual(model.scenario, .connected)

        // Race case: status poll notices `!running` just before process exit stderr arrives.
        controller.snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: false,
            state: "stopped",
            socksListen: "",
            traffic: nil
        )
        model.refreshRuntimeStatus()
        XCTAssertEqual(model.scenario, .transportFailed)
        XCTAssertFalse(model.isServiceEnabled)

        // Foreground process exit arrives with session-expired stderr -> upgrades to credentialRejected!
        controller.onUnexpectedDisconnect?(
            NJUConnectBackendError(message: "aTrust transport: saved aTrust session has expired")
        )
        XCTAssertEqual(model.scenario, .credentialRejected)
        XCTAssertFalse(model.isServiceEnabled)
        XCTAssertEqual(model.retryTitle, "Reset")
        XCTAssertEqual(model.retryDetail, "Saved session expired. Sign in again.")
        XCTAssertEqual(model.actionMessage, "aTrust transport: saved aTrust session has expired")

        // Subsequent polls must keep the credential recovery prompt intact while user interacts with it.
        model.beginCredentialRecovery()
        XCTAssertTrue(model.isReconfiguringCredentials)
        XCTAssertTrue(model.canForgetSession)
        model.refreshRuntimeStatus()
        XCTAssertEqual(model.scenario, .credentialRejected)
        XCTAssertTrue(model.isReconfiguringCredentials)
    }

    @MainActor
    func testTrafficSamplesArePreservedAcrossPanelReopenAndClearedOnBackendSwitchOrDisconnect() {
        let controller = FakeController()
        let model = DesignModel(controller: controller)
        model.setTrafficMonitoringActive(true)

        for second in 2...4 {
            controller.snapshot = NJUConnectRuntimeSnapshot(
                configured: true,
                running: true,
                state: "connected",
                socksListen: "127.0.0.1:1081",
                traffic: NJUConnectTrafficSnapshot(
                    uploadBytes: UInt64(second * 1_000),
                    downloadBytes: UInt64(second * 5_000),
                    activeConnections: 2,
                    sampledAtUnixMilli: Int64(second * 1_000)
                ),
                profile: "community-utls"
            )
            controller.statusMonitorCompletion?(.success(controller.snapshot))
        }
        XCTAssertEqual(model.uploadRateSamples.count, 3)
        XCTAssertEqual(model.downloadRateSamples.count, 3)

        // Close and reopen the menu-bar panel after 10 seconds while still connected.
        model.setTrafficMonitoringActive(false)
        XCTAssertEqual(model.uploadRateSamples.count, 3)
        XCTAssertEqual(model.downloadRateSamples.count, 3)
        XCTAssertEqual(model.rates.downloadBytesPerSecond, 0)

        controller.snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: true,
            state: "connected",
            socksListen: "127.0.0.1:1081",
            traffic: NJUConnectTrafficSnapshot(
                uploadBytes: 14_000,
                downloadBytes: 70_000,
                activeConnections: 2,
                sampledAtUnixMilli: 14_000
            ),
            profile: "community-utls"
        )
        model.setTrafficMonitoringActive(true)
        // Existing samples stay immediately visible upon reopen without a bogus 10s spike.
        XCTAssertEqual(model.uploadRateSamples.count, 3)
        XCTAssertEqual(model.downloadRateSamples.count, 3)

        // Next 1s watch sample appends smoothly.
        controller.snapshot = NJUConnectRuntimeSnapshot(
            configured: true,
            running: true,
            state: "connected",
            socksListen: "127.0.0.1:1081",
            traffic: NJUConnectTrafficSnapshot(
                uploadBytes: 15_500,
                downloadBytes: 78_000,
                activeConnections: 2,
                sampledAtUnixMilli: 15_000
            ),
            profile: "community-utls"
        )
        controller.statusMonitorCompletion?(.success(controller.snapshot))
        XCTAssertEqual(model.uploadRateSamples.count, 4)
        XCTAssertEqual(model.downloadRateSamples.last, 8_000)

        // Switching backend clears sparkline samples for the new connection.
        model.activateBackend(.aTrust)
        XCTAssertTrue(model.uploadRateSamples.isEmpty)
        XCTAssertTrue(model.downloadRateSamples.isEmpty)
    }

    @MainActor
    func testRealControllerRecoversWatchStreamTerminationAndSurfacesUnexpectedATrustExit() async throws {
        let tempDir = FileManager.default.temporaryDirectory
            .appendingPathComponent("nju-connect-controller-test-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: tempDir, withIntermediateDirectories: true)
        addTeardownBlock {
            try? FileManager.default.removeItem(at: tempDir)
        }

        let stateFile = tempDir.appendingPathComponent("watch-count")
        let envDumpFile = tempDir.appendingPathComponent("env-dump")
        let helperScript = tempDir.appendingPathComponent("fake-nju-connect")
        let holdFlagFile = tempDir.appendingPathComponent("hold-atrust")
        let script = """
        #!/bin/sh
        printf "HOME=%s\\nPATH=%s\\n" "$HOME" "$PATH" > "\(envDumpFile.path)"
        if [ "$1" = "configure" ]; then
            exit 0
        fi
        if [ "$1" = "disconnect" ]; then
            exit 0
        fi
        if [ "$1" = "doctor" ]; then
            printf '{"ready":true}\\n'
            exit 0
        fi
        if [ "$1" = "status" ] && [ "$2" = "--json" ] && [ "$3" = "--watch" ]; then
            count=0
            if [ -f "\(stateFile.path)" ]; then
                count=$(cat "\(stateFile.path)")
            fi
            count=$((count + 1))
            printf "%s" "$count" > "\(stateFile.path)"
            if [ "$count" -eq 1 ]; then
                printf '{"running":true,"state":"connected","profile":"community-utls","socks_listen":"127.0.0.1:1081"}\\n'
                exit 1
            fi
            printf '{"running":true,"state":"connected","profile":"community-utls","socks_listen":"127.0.0.1:1081"}\\n'
            sleep 5
            exit 0
        fi
        if [ "$1" = "status" ] && [ "$2" = "--json" ]; then
            printf '{"running":false,"state":"stopped"}\\n'
            exit 1
        fi
        if [ "$1" = "connect" ] && [ "$2" = "--verification-code-stdin" ]; then
            printf 'backend: atrust\\nauthentication: accepted\\n'
            if [ -f "\(holdFlagFile.path)" ]; then
                sleep 10
                exit 0
            fi
            sleep 0.15
            printf 'aTrust transport: saved aTrust session has expired\\n' >&2
            exit 1
        fi
        exit 0
        """
        try script.write(to: helperScript, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: helperScript.path)

        let controller = NJUConnectController(
            helperURL: helperScript,
            watchRetryDelay: .milliseconds(60)
        )

        var receivedStates: [Bool] = []
        let watchRecovered = expectation(description: "watch stream recovered after unexpected exit")
        var fulfilledWatch = false
        controller.startStatusMonitoring { result in
            if case .success(let snapshot) = result {
                receivedStates.append(snapshot.running)
                // Expected sequence: true (first watch line) -> false (immediate readStatus fallback on exit) -> true (relaunched watch!)
                if receivedStates.count >= 3,
                   receivedStates.contains(false),
                   receivedStates.last == true,
                   !fulfilledWatch
                {
                    fulfilledWatch = true
                    watchRecovered.fulfill()
                }
            }
        }
        await fulfillment(of: [watchRecovered], timeout: 3.0)
        controller.stopStatusMonitoring()

        let envLog = try String(contentsOf: envDumpFile, encoding: .utf8)
        XCTAssertTrue(envLog.contains("PATH=/usr/bin:/bin:/usr/sbin:/sbin"), "Child process must use normalized helper environment.")

        let handoffCompleted = expectation(description: "aTrust handoff succeeded")
        let unexpectedExitObserved = expectation(description: "aTrust post-handoff exit surfaced")
        var capturedDisconnectError: NJUConnectBackendError?
        controller.onUnexpectedDisconnect = { error in
            capturedDisconnectError = error
            unexpectedExitObserved.fulfill()
        }
        controller.connect(
            backend: .aTrust,
            verificationRequested: {},
            completion: { result in
                if case .success = result {
                    handoffCompleted.fulfill()
                }
            }
        )
        await fulfillment(of: [handoffCompleted, unexpectedExitObserved], timeout: 3.0)
        XCTAssertEqual(
            capturedDisconnectError?.localizedDescription,
            "aTrust transport: saved aTrust session has expired"
        )

        // User-initiated disconnect() must NOT fire onUnexpectedDisconnect.
        try "1".write(to: holdFlagFile, atomically: true, encoding: .utf8)
        var spuriousUnexpectedDisconnect = false
        controller.onUnexpectedDisconnect = { _ in
            spuriousUnexpectedDisconnect = true
        }
        let secondHandoff = expectation(description: "second aTrust handoff succeeded")
        controller.connect(
            backend: .aTrust,
            verificationRequested: {},
            completion: { result in
                if case .success = result {
                    secondHandoff.fulfill()
                }
            }
        )
        await fulfillment(of: [secondHandoff], timeout: 3.0)

        let explicitDisconnect = expectation(description: "explicit disconnect completed")
        controller.disconnect { _ in
            explicitDisconnect.fulfill()
        }
        await fulfillment(of: [explicitDisconnect], timeout: 3.0)
        try? await Task.sleep(for: .milliseconds(100))
        XCTAssertFalse(spuriousUnexpectedDisconnect)
    }

    @MainActor
    func testWindowSizeSynchronizerShrinksMenuBarWindowOnForcedDisconnectWithoutBlankBlock() async {
        _ = NSApplication.shared
        let speedTest = SpeedTestController(previewState: .idle)
        let model = DesignModel(scenario: .connected, backend: .easyConnect)

        let hostingView = NSHostingView(rootView: DashboardView(model: model, speedTest: speedTest))
        configureIntrinsicHostingView(hostingView)

        let window = NSWindow(
            contentRect: NSRect(x: 200, y: 500, width: 292, height: 320),
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentView = hostingView
        hostingView.layoutSubtreeIfNeeded()
        await drainMainQueue()

        let connectedSize = window.contentRect(forFrameRect: window.frame).size
        let anchoredTopY = window.frame.maxY
        XCTAssertEqual(connectedSize.width, 292, accuracy: 1)
        XCTAssertGreaterThan(connectedSize.height, 235)
        XCTAssertEqual(connectedSize.height, ceil(hostingView.intrinsicContentSize.height), accuracy: 1)

        // Simulate forced disconnect while the panel window is closed in the background
        // with an artificially stale oversized height (simulating NSStatusBarWindow bug).
        model.handleUnexpectedDisconnect(nil)
        window.setContentSize(NSSize(width: 292, height: connectedSize.height + 40))
        window.setFrameTopLeftPoint(NSPoint(x: window.frame.minX, y: anchoredTopY))

        // Re-exposing the menu-bar window must immediately shrink away the TrafficRow gap.
        NotificationCenter.default.post(name: NSWindow.didExposeNotification, object: window)
        await drainMainQueue()

        let disconnectedSize = window.contentRect(forFrameRect: window.frame).size
        let expectedDisconnectedHeight = ceil(hostingView.intrinsicContentSize.height)
        XCTAssertEqual(disconnectedSize.width, 292, accuracy: 1)
        XCTAssertEqual(disconnectedSize.height, expectedDisconnectedHeight, accuracy: 1)
        XCTAssertLessThan(
            disconnectedSize.height,
            connectedSize.height - 85,
            "Removing TrafficRow on forced disconnect must shrink the window height to match intrinsic size instead of leaving a blank block."
        )
        XCTAssertEqual(
            window.frame.maxY,
            anchoredTopY,
            accuracy: 1,
            "Top edge of the menu-bar panel must stay anchored beneath the status bar."
        )
        window.close()
    }

    @MainActor
    func testPanelSnapshotsRenderCrisplyAndExportWhenRequested() async throws {
        _ = NSApplication.shared
        let speedTest = SpeedTestController(previewState: .completed)

        let singleSampleModel = DesignModel(scenario: .connected, backend: .easyConnect)
        singleSampleModel.setPreviewTrafficRateSamples(download: [840_000], upload: [120_000])
        let singleSampleImage = try await renderPanelPNG(model: singleSampleModel, speedTest: speedTest)

        let multiSampleModel = DesignModel(scenario: .connected, backend: .aTrust)
        let multiSampleImage = try await renderPanelPNG(model: multiSampleModel, speedTest: speedTest)

        let forcedDisconnectModel = DesignModel(scenario: .connected, backend: .easyConnect)
        forcedDisconnectModel.handleUnexpectedDisconnect(nil)
        let forcedDisconnectImage = try await renderPanelPNG(model: forcedDisconnectModel, speedTest: speedTest)

        let sessionExpiredModel = DesignModel(scenario: .connected, backend: .aTrust)
        sessionExpiredModel.handleUnexpectedDisconnect(
            NJUConnectBackendError(message: "aTrust transport: saved aTrust session has expired")
        )
        let sessionExpiredImage = try await renderPanelPNG(model: sessionExpiredModel, speedTest: speedTest)

        XCTAssertGreaterThan(singleSampleImage.heightPx, forcedDisconnectImage.heightPx + 180)
        XCTAssertEqual(singleSampleImage.widthPx, 292 * 2)
        XCTAssertEqual(forcedDisconnectImage.widthPx, 292 * 2)

        if let exportPath = ProcessInfo.processInfo.environment["NJU_CONNECT_EXPORT_SNAPSHOTS_DIR"],
           !exportPath.isEmpty
        {
            let directory = URL(fileURLWithPath: exportPath, isDirectory: true)
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try singleSampleImage.pngData.write(
                to: directory.appendingPathComponent("macos-panel-connected-single-sample.png")
            )
            try multiSampleImage.pngData.write(
                to: directory.appendingPathComponent("macos-panel-connected-atrust.png")
            )
            try forcedDisconnectImage.pngData.write(
                to: directory.appendingPathComponent("macos-panel-forced-disconnect-recovery.png")
            )
            try sessionExpiredImage.pngData.write(
                to: directory.appendingPathComponent("macos-panel-session-expired-recovery.png")
            )
        }
    }

    private struct RenderedPNG {
        let pngData: Data
        let widthPx: Int
        let heightPx: Int
    }

    private final class ActiveSnapshotWindow: NSWindow {
        override var canBecomeKey: Bool { true }
        override var isKeyWindow: Bool { true }
        override var isMainWindow: Bool { true }
    }

    @MainActor
    private func renderPanelPNG(
        model: DesignModel,
        speedTest: SpeedTestController
    ) async throws -> RenderedPNG {
        let cardView = DashboardView(model: model, speedTest: speedTest)
            .background(Color(nsColor: .windowBackgroundColor))
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Color.black.opacity(0.12), lineWidth: 1)
            )
            .environment(\.colorScheme, .light)
            .environment(\.controlActiveState, .key)

        let hostingView = NSHostingView(rootView: cardView)
        configureIntrinsicHostingView(hostingView)
        hostingView.wantsLayer = true
        hostingView.appearance = NSAppearance(named: .aqua)

        let window = ActiveSnapshotWindow(
            contentRect: NSRect(x: -4_000, y: -4_000, width: 292, height: 320),
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.isOpaque = false
        window.backgroundColor = .clear
        window.appearance = NSAppearance(named: .aqua)
        window.contentView = hostingView

        hostingView.layoutSubtreeIfNeeded()
        await drainMainQueue()
        hostingView.layoutSubtreeIfNeeded()
        window.displayIfNeeded()

        let bounds = hostingView.bounds
        let scale = 2
        let pixelWidth = Int(ceil(bounds.width)) * scale
        let pixelHeight = Int(ceil(bounds.height)) * scale

        let rep = try XCTUnwrap(
            NSBitmapImageRep(
                bitmapDataPlanes: nil,
                pixelsWide: pixelWidth,
                pixelsHigh: pixelHeight,
                bitsPerSample: 8,
                samplesPerPixel: 4,
                hasAlpha: true,
                isPlanar: false,
                colorSpaceName: .deviceRGB,
                bytesPerRow: 0,
                bitsPerPixel: 0
            )
        )
        rep.size = bounds.size
        if let aqua = NSAppearance(named: .aqua) {
            aqua.performAsCurrentDrawingAppearance {
                hostingView.cacheDisplay(in: bounds, to: rep)
            }
        } else {
            hostingView.cacheDisplay(in: bounds, to: rep)
        }
        window.close()

        let data = try XCTUnwrap(rep.representation(using: .png, properties: [:]))
        return RenderedPNG(pngData: data, widthPx: pixelWidth, heightPx: pixelHeight)
    }

    @MainActor
    private func drainMainQueue() async {
        await withCheckedContinuation { continuation in
            DispatchQueue.main.async {
                DispatchQueue.main.async {
                    continuation.resume()
                }
            }
        }
    }
}
