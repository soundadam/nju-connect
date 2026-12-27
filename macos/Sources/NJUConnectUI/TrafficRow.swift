import SwiftUI

struct TrafficRow: View {
    @ObservedObject var model: DesignModel

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            PanelSectionTitle("实时流量")

            PanelChart(
                series: [
                    MetricSparklineSeries(id: "download", samples: model.downloadRateSamples, color: .brand, filled: true),
                    MetricSparklineSeries(id: "upload", samples: model.uploadRateSamples, color: .secondary),
                ],
                placeholder: "采样中…"
            )

            HStack(alignment: .top, spacing: 8) {
                PanelStat(
                    label: "下行",
                    value: formatRate(model.rates.downloadBytesPerSecond),
                    tint: .brand,
                    detail: formatBytes(model.downloadBytes)
                )
                PanelStat(
                    label: "上行",
                    value: formatRate(model.rates.uploadBytesPerSecond),
                    tint: .secondary,
                    detail: formatBytes(model.uploadBytes)
                )
                PanelStat(
                    label: "连接数",
                    value: "\(model.activeConnections)"
                )
            }
        }
        .padding(.horizontal, 12)
        .padding(.top, 9)
        .padding(.bottom, 10)
    }
}
