import Foundation
import SwiftUI

/// The speed-test popover, built from the same rows as the panel: a status
/// header, then latency and bandwidth sections split by hairlines.
struct CampusSpeedInspector: View {
    @ObservedObject var speedTest: SpeedTestController

    var body: some View {
        VStack(spacing: 0) {
            InspectorHeader(speedTest: speedTest)
            Divider()
            LatencySection(speedTest: speedTest)
            Divider()
            BandwidthSection(speedTest: speedTest)
        }
        .frame(width: 292)
        .fixedSize(horizontal: false, vertical: true)
        .tint(.brand)
    }
}

private struct InspectorHeader: View {
    @ObservedObject var speedTest: SpeedTestController

    var body: some View {
        HStack(spacing: 8) {
            let summary = campusSpeedSummary(for: speedTest)
            Group {
                if summary.showsProgress {
                    ProgressView()
                        .controlSize(.mini)
                } else {
                    StatusDot(tint: summary.tint)
                }
            }
            .frame(width: 12)

            VStack(alignment: .leading, spacing: 1) {
                Text("校园测速")
                    .font(.system(size: 13, weight: .semibold))
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            Spacer(minLength: 6)

            Button {
                speedTest.refreshReachability()
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 11, weight: .semibold))
            }
            .buttonStyle(.borderless)
            .foregroundStyle(.secondary)
            .disabled(speedTest.isLatencySampling || speedTest.isRunning)
            .help("重新探测 speed.nju.edu.cn")
            .accessibilityLabel("重新探测")
        }
        .padding(.horizontal, 12)
        .padding(.top, 10)
        .padding(.bottom, 8)
    }

    private var subtitle: String {
        let route = speedTest.route.map(campusRouteTitle) ?? "待探测"
        return "speed.nju.edu.cn · \(route)"
    }
}

private struct LatencySection: View {
    @ObservedObject var speedTest: SpeedTestController

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            PanelSectionTitle("延迟")

            PanelChart(
                series: [
                    MetricSparklineSeries(id: "latency", samples: speedTest.latencySamples, color: .brand, filled: true),
                ],
                placeholder: "暂无数据"
            )

            HStack(alignment: .top, spacing: 8) {
                PanelStat(label: "中位", value: milliseconds(median(of: speedTest.latencySamples)))
                PanelStat(label: "最小", value: milliseconds(speedTest.latencySamples.min()))
                PanelStat(label: "最大", value: milliseconds(speedTest.latencySamples.max()))
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
    }

    private func milliseconds(_ value: Double?) -> String {
        value.map { String(format: "%.0f ms", $0) } ?? "—"
    }
}

private struct BandwidthSection: View {
    @ObservedObject var speedTest: SpeedTestController

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            PanelSectionTitle(title: "带宽") {
                bandwidthAction
            }

            PanelChart(
                series: [
                    MetricSparklineSeries(id: "download", samples: speedTest.downloadSamples, color: .brand, filled: true),
                    MetricSparklineSeries(id: "upload", samples: speedTest.uploadSamples, color: .secondary),
                ],
                placeholder: "暂无数据"
            )

            HStack(alignment: .top, spacing: 8) {
                PanelStat(
                    label: "下行",
                    value: mbps(speedTest.downloadMbps ?? speedTest.lastResult?.downloadMbps),
                    tint: .brand
                )
                PanelStat(
                    label: "上行",
                    value: mbps(speedTest.uploadMbps ?? speedTest.lastResult?.uploadMbps),
                    tint: .secondary
                )
                PanelStat(
                    label: "Ping",
                    value: speedTest.lastResult?.pingMs.map { String(format: "%.0f ms", $0) } ?? "—"
                )
            }

            if let status {
                Text(status)
                    .font(.system(size: 10))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(.horizontal, 12)
        .padding(.top, 9)
        .padding(.bottom, 10)
    }

    private func mbps(_ value: Double?) -> String {
        value.map { String(format: "%.0f Mbps", $0) } ?? "—"
    }

    @ViewBuilder
    private var bandwidthAction: some View {
        if speedTest.isRunning {
            Button("取消", action: speedTest.cancel)
                .controlSize(.small)
        } else if speedTest.phase == .componentRequired {
            Button("安装组件", action: speedTest.confirmComponentDownload)
                .controlSize(.small)
                .disabled(speedTest.componentInstallSource.isEmpty)
                .help(componentDownloadDescription)
        } else if speedTest.phase == .connectionRequired, speedTest.canRetryAfterConnection {
            Button("重试", action: speedTest.retryAfterConnection)
                .controlSize(.small)
        } else if speedTest.phase == .connectionRequired {
            Text("请先连接")
                .font(.system(size: 11))
                .foregroundStyle(.tertiary)
        } else {
            Button(
                campusSpeedResultText(for: speedTest) == nil ? "测速" : "重测",
                action: speedTest.start
            )
            .controlSize(.small)
        }
    }

    /// What the run is doing, or why it cannot run; nothing once it has a
    /// result, since the figures above already say it.
    private var status: String? {
        if let live = campusLiveMeasurementText(for: speedTest) {
            return "测速中 \(live)"
        }
        switch speedTest.phase {
        case .downloading:
            return "正在安装测速组件…"
        case .probing:
            return "正在探测线路…"
        case .measuring:
            return "测速中…"
        case .componentRequired, .connectionRequired, .failed:
            return speedTest.message
        case .idle, .completed:
            return nil
        }
    }

    private var componentDownloadDescription: String {
        guard !speedTest.componentInstallSource.isEmpty else {
            return "Install with: brew install soundadam/tap/librespeed-cli-nju-connect"
        }
        return "\(speedTest.componentVersion) · Homebrew"
    }
}
