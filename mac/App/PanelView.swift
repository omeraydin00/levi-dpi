import AppKit
import SwiftUI

/// Menü çubuğu ikonuna tıklayınca açılan panel. Telefon uygulamasıyla aynı
/// düzen (Design.swift), altında Mac'e özel iki şey: ağa açma ve çıkış.
struct PanelView: View {
    static let size = NSSize(width: 320, height: 600)

    @ObservedObject var model: PanelModel
    let quit: () -> Void

    private let how = [
        "Düğmeye tıkla; Discord gibi engelli siteler bu Mac'te açılır.",
        "Hesap ya da ayar gerekmez.",
        "İşin bitince aynı düğmeyle kapat.",
    ]

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 0) {
                Mark(progress: 1)
                    .frame(width: 30, height: 30)
                Text("levi-dpi")
                    .font(.system(size: 15, weight: .medium))
            }
            .padding(.top, 12)

            PowerButton(isOn: model.isOn, diameter: 124) {
                model.toggle()
            }
            .frame(height: 214)

            Text(model.isOn ? "Açık" : "Kapalı")
                .font(.system(size: 26, weight: .bold))

            StatusLine(isOn: model.isOn, since: model.since, offHint: "Açmak için tıkla")
                .padding(.top, 4)

            ScrollView {
                StatusCard(
                    isOn: model.isOn,
                    opened: model.opened,
                    error: model.errorText,
                    how: how
                )
                .padding(.horizontal, 16)
                .padding(.top, 20)
                .padding(.bottom, 14)
            }

            Divider()
            footer
        }
        .frame(width: Self.size.width, height: Self.size.height)
    }

    private var footer: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text("Aynı Wi-Fi'daki telefonlara da aç")
                    .font(.system(size: 13))
                Spacer()
                Toggle("", isOn: Binding(get: { model.lan }, set: { model.setLAN($0) }))
                    .labelsHidden()
                    .toggleStyle(.switch)
                    .controlSize(.small)
                    .disabled(model.busy)
            }

            HStack {
                Text("Mac açılınca başlat")
                    .font(.system(size: 13))
                Spacer()
                Toggle("", isOn: Binding(get: { model.autostart }, set: { model.setAutostart($0) }))
                    .labelsHidden()
                    .toggleStyle(.switch)
                    .controlSize(.small)
            }

            if model.isOn && model.lan && !model.phoneURL.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Telefonda Wi-Fi > Proxy > Otomatik alanına yaz:")
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                    HStack {
                        Text(model.phoneURL)
                            .font(.system(size: 11.5, design: .monospaced))
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .textSelection(.enabled)
                        Spacer()
                        Button {
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(model.phoneURL, forType: .string)
                        } label: {
                            Image(systemName: "doc.on.doc")
                        }
                        .buttonStyle(.plain)
                        .foregroundStyle(.secondary)
                        .help("Kopyala")
                    }
                }
            }

            HStack {
                if let tag = model.newVersion {
                    Button {
                        if let url = URL(string: "https://github.com/omeraydin00/levi-dpi/releases/latest") {
                            NSWorkspace.shared.open(url)
                        }
                    } label: {
                        Text("Yeni sürüm var: \(tag)")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(Brand.blue)
                    }
                    .buttonStyle(.plain)
                    .help("İndirme sayfasını aç")
                } else {
                    Text(version)
                        .font(.system(size: 11))
                        .foregroundStyle(.tertiary)
                }
                Spacer()
                Button("Çıkış", action: quit)
                    .buttonStyle(.plain)
                    .font(.system(size: 13))
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 12)
    }

    private var version: String {
        let v = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        return v.map { "v\($0)" } ?? ""
    }
}
