import Foundation
import SwiftUI

/// Go çekirdeğine (mac/bridge) yapılan çağrılar. Başlatma ve durdurma sistem
/// ayarını değiştirdiği için bir an sürer; ana iş parçacığında çağrılmaz.
enum Core {
    struct State: Sendable {
        var running: Bool
        var error: String?
        var phoneURL: String
    }

    /// Çalışanı durdurur, isteniyorsa verilen ayarla yeniden başlatır.
    static func apply(on: Bool, lan: Bool) -> State {
        LeviStop()
        var error: String?
        if on, let raw = LeviStart(lan ? 1 : 0) {
            error = String(cString: raw)
            free(raw)
        }
        return State(running: LeviRunning() != 0, error: error, phoneURL: take(LeviPhoneURL()))
    }

    /// Mac açılınca başlatmayı açar ya da kapatır; hata varsa metnini döner.
    static func setAutostart(_ on: Bool) -> String? {
        let app = strdup(Bundle.main.bundlePath)
        defer { free(app) }
        guard let raw = LeviSetAutostart(app, on ? 1 : 0) else { return nil }
        return take(raw)
    }

    static func opened() -> [String] {
        take(LeviOpened()).split(separator: "\n").map(String.init)
    }

    private static func take(_ raw: UnsafeMutablePointer<CChar>?) -> String {
        guard let raw else { return "" }
        defer { free(raw) }
        return String(cString: raw)
    }
}

/// Panelin gösterdiği durum.
@MainActor
final class PanelModel: ObservableObject {
    @Published var isOn = false
    @Published var busy = false
    @Published var since: Date?
    @Published var opened: [String] = []
    @Published var errorText: String?
    @Published var lan = false
    @Published var phoneURL = ""
    @Published var autostart = false

    /// Açık/kapalı değişince çağrılır (menü çubuğu ikonu için).
    var onChange: ((Bool) -> Void)?

    private var timer: Timer?
    private static let autostartKey = "macAcilincaBaslat"

    init() {
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.refreshOpened() }
        }
        setUpAutostart()
    }

    /// "Mac açılınca başlat" ilk açılışta açık gelir. Tercih uygulama
    /// ayarlarında durur ve kayıt her açılışta ona göre yeniden yazılır:
    /// uygulama taşınmış ya da güncellenmiş olabilir, temizleyici de eski
    /// kopyayı silinmiş sayıp kaydı kaldırmış olabilir.
    private func setUpAutostart() {
        let wanted = UserDefaults.standard.object(forKey: Self.autostartKey) as? Bool ?? true
        _ = Core.setAutostart(wanted)
        autostart = LeviAutostart() != 0
    }

    func setAutostart(_ on: Bool) {
        UserDefaults.standard.set(on, forKey: Self.autostartKey)
        if let err = Core.setAutostart(on) {
            errorText = err
        }
        autostart = LeviAutostart() != 0
    }

    func turnOn() {
        apply(on: true)
    }

    func toggle() {
        apply(on: !isOn)
    }

    /// Ağa açma ayarı değişince, çalışıyorsa yeni ayarla yeniden başlatır.
    func setLAN(_ value: Bool) {
        guard value != lan else { return }
        lan = value
        if isOn { apply(on: true) }
    }

    private func apply(on: Bool) {
        guard !busy else { return }
        busy = true
        let lan = self.lan
        Task.detached(priority: .userInitiated) {
            let state = Core.apply(on: on, lan: lan)
            await MainActor.run { self.finish(state) }
        }
    }

    private func finish(_ state: Core.State) {
        busy = false
        errorText = state.error
        phoneURL = state.phoneURL
        if state.running != isOn {
            isOn = state.running
            since = state.running ? Date() : nil
            onChange?(state.running)
        }
        refreshOpened()
    }

    private func refreshOpened() {
        let sites = isOn ? Core.opened() : []
        if sites != opened { opened = sites }
    }
}
