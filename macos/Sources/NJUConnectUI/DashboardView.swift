import SwiftUI

struct DashboardView: View {
    @ObservedObject var model: DesignModel
    @ObservedObject var speedTest: SpeedTestController

    var body: some View {
        VStack(spacing: 0) {
            DashboardHeader(model: model)
            BackendSwitch(model: model)

            Divider()
            CampusSpeedSummaryRow(speedTest: speedTest)

            // The switch and the speed row stay fixed at the top; conditional
            // rows below resize synchronously without animated removal transitions
            // that could trap stale container height in MenuBarExtra(.window).
            VStack(spacing: 0) {
                VPNContextRows(model: model)

                if !model.showsCredentialSetup,
                   model.phase == .connected || model.phase == .reconnecting
                {
                    Divider()
                    TrafficRow(model: model)
                }
            }
        }
        .frame(width: 292)
        .fixedSize(horizontal: false, vertical: true)
        .background(
            WindowSizeSynchronizer(width: 292, token: model.panelLayoutToken)
        )
        .tint(.brand)
        .onAppear {
            model.setTrafficMonitoringActive(true)
            speedTest.setVPNConnected(model.phase == .connected)
            speedTest.beginLatencySamplingIfNeeded()
        }
        .onDisappear {
            model.setTrafficMonitoringActive(false)
        }
        .task {
            // Keeps the speed row's verdict current while the panel stays
            // open, so a tunnel that drops shows up without reopening it.
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(30))
                speedTest.beginLatencySamplingIfNeeded(maxAge: 30)
            }
        }
        .onChange(of: model.phase) { phase in
            speedTest.setVPNConnected(phase == .connected)
        }
    }
}
