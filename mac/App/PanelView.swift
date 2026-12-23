import AppKit
import SwiftUI

/// Menü çubuğu ikonuna tıklayınca açılan panel. Telefon uygulamasıyla aynı
/// düzen (Design.swift), altında Mac'e özel iki şey: açılışta başlatma ve çıkış.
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

            StatusLine(isOn: model.isOn, since: model.since, offHint: model.needsAdmin ? "İzin bekliyor" : "Açmak için tıkla")
                .padding(.top, 4)

            ScrollView {
                Group {
                    if model.needsAdmin && !model.isOn {
                        AccessCard(busy: model.busy, error: model.errorText) { model.grantAccess() }
                    } else {
                        StatusCard(
                            isOn: model.isOn,
                            opened: model.opened,
                            error: model.errorText,
                            how: how
                        )
                    }
                }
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
                Text("Mac açılınca başlat")
                    .font(.system(size: 13))
                Spacer()
                Toggle("", isOn: Binding(get: { model.autostart }, set: { model.setAutostart($0) }))
                    .labelsHidden()
                    .toggleStyle(.switch)
                    .controlSize(.small)
            }

            if let note = model.conflict {
                Text(note)
                    .font(.system(size: 11))
                    .foregroundStyle(.orange)
                    .fixedSize(horizontal: false, vertical: true)
            }

            if let note = model.updateNote {
                Text(note)
                    .font(.system(size: 11))
                    .foregroundStyle(.orange)
                    .fixedSize(horizontal: false, vertical: true)
            }

            HStack {
                if model.updating {
                    HStack(spacing: 6) {
                        ProgressView()
                            .controlSize(.small)
                        Text("Güncelleniyor")
                            .font(.system(size: 12))
                            .foregroundStyle(.secondary)
                    }
                } else if let tag = model.newVersion, model.canInstallUpdate {
                    Button {
                        model.installUpdate()
                    } label: {
                        Text("\(tag) sürümüne güncelle")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(Brand.blue)
                    }
                    .buttonStyle(.plain)
                    .help("Yeni sürümü indirir ve levi-dpi'yi yeniden açar")
                } else if let tag = model.newVersion {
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
                    HStack(spacing: 8) {
                        Text(version)
                            .font(.system(size: 11))
                            .foregroundStyle(.tertiary)
                        checkButton
                    }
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

    /// Yeni sürüm yokken sürüm numarasının yanında durur.
    @ViewBuilder private var checkButton: some View {
        switch model.checkState {
        case .checking:
            HStack(spacing: 4) {
                ProgressView()
                    .controlSize(.mini)
                Text("Bakılıyor")
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
            }
        case .upToDate:
            Text("Güncel")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
        case .failed, .idle:
            Button {
                model.checkUpdate(manual: true)
            } label: {
                Text(model.checkState == .failed ? "Bakılamadı, tekrar dene" : "Güncellemeyi denetle")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Brand.blue)
            }
            .buttonStyle(.plain)
        }
    }

    private var version: String {
        let v = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        return v.map { "v\($0)" } ?? ""
    }
}
