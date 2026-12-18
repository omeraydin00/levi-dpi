import Foundation
import NetworkExtension

/// Sistemdeki VPN kaydını yönetir: oluşturur, açar, kapatır, durumunu izler.
@MainActor
final class TunnelController: ObservableObject {
    @Published private(set) var status: NEVPNStatus = .invalid
    /// Bağlantının kurulduğu an; ekrandaki süre sayacı bundan hesaplanır.
    @Published private(set) var connectedSince: Date?
    @Published private(set) var opened: [String] = []
    @Published var errorText: String?

    private var manager: NETunnelProviderManager?
    private var observer: NSObjectProtocol?

    var isOn: Bool {
        status == .connected || status == .connecting || status == .reasserting
    }

    init() {
        Task { await load() }
    }

    private func load() async {
        do {
            let managers = try await NETunnelProviderManager.loadAllFromPreferences()
            let manager = managers.first ?? NETunnelProviderManager()
            self.manager = manager
            sync()
            observer = NotificationCenter.default.addObserver(
                forName: .NEVPNStatusDidChange,
                object: manager.connection,
                queue: .main
            ) { [weak self] _ in
                Task { @MainActor in
                    self?.sync()
                }
            }
        } catch {
            errorText = error.localizedDescription
        }
    }

    private func sync() {
        guard let connection = manager?.connection else { return }
        status = connection.status
        connectedSince = connection.status == .connected ? connection.connectedDate : nil
    }

    func toggle() async {
        guard let manager else { return }
        errorText = nil
        if isOn {
            manager.connection.stopVPNTunnel()
            return
        }
        do {
            let proto = NETunnelProviderProtocol()
            proto.providerBundleIdentifier = (Bundle.main.bundleIdentifier ?? "app.levidpi") + ".tunnel"
            proto.serverAddress = "Bu cihaz"
            manager.protocolConfiguration = proto
            manager.localizedDescription = "levi-dpi"
            manager.isEnabled = true
            try await manager.saveToPreferences()
            // İlk kayıttan sonra yeniden yüklemeden başlatmak hata verir.
            try await manager.loadFromPreferences()
            try manager.connection.startVPNTunnel()
        } catch {
            errorText = error.localizedDescription
        }
    }

    /// Uzantıdan bu oturumda açılan sitelerin listesini ister.
    func refreshOpened() {
        guard status == .connected,
              let session = manager?.connection as? NETunnelProviderSession
        else {
            opened = []
            return
        }
        try? session.sendProviderMessage(Data([1])) { [weak self] data in
            let text = data.flatMap { String(data: $0, encoding: .utf8) } ?? ""
            let sites = text.split(separator: "\n").map(String.init)
            Task { @MainActor in self?.opened = sites }
        }
    }
}
