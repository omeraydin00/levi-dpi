import SwiftUI

@main
struct LeviDPIApp: App {
    var body: some Scene {
        WindowGroup {
            ContentView()
        }
    }
}

/// Tek ekran: aç/kapat düğmesi, durum ve bu oturumda açılan siteler.
/// Parçalar Design.swift'te; macOS uygulaması da aynılarını kullanır.
struct ContentView: View {
    @StateObject private var tunnel = TunnelController()
    private let timer = Timer.publish(every: 2, on: .main, in: .common).autoconnect()

    private let how = [
        "Ortadaki düğmeye dokun; Discord gibi engelli uygulamalar ve siteler açılır.",
        "İlk seferde telefon VPN izni sorar, onaylaman yeter.",
        "Hesap ya da ayar gerekmez. İşin bitince aynı düğmeyle kapat.",
    ]

    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                HStack(spacing: 2) {
                    Mark(progress: 1)
                        .frame(width: 34, height: 34)
                    Text("levi-dpi")
                        .font(.system(size: 19, weight: .medium))
                }
                .padding(.top, 14)

                PowerButton(isOn: tunnel.isOn) {
                    Task { await tunnel.toggle() }
                }
                .frame(height: 300)

                Text(tunnel.isOn ? "Açık" : "Kapalı")
                    .font(.system(size: 34, weight: .bold))

                StatusLine(
                    isOn: tunnel.isOn,
                    since: tunnel.connectedSince,
                    offHint: "Açmak için dokun"
                )
                .padding(.top, 6)

                StatusCard(
                    isOn: tunnel.isOn,
                    opened: tunnel.opened,
                    error: tunnel.errorText,
                    how: how
                )
                .padding(.top, 32)
                .padding(.horizontal, 20)
            }
            .padding(.bottom, 24)
        }
        .background(Palette.background.ignoresSafeArea())
        .onReceive(timer) { _ in tunnel.refreshOpened() }
    }
}
