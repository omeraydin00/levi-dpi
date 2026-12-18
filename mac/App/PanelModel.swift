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

    /// Açık/kapalı değişince çağrılır (menü çubuğu ikonu için).
    var onChange: ((Bool) -> Void)?

    private var timer: Timer?

    init() {
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.refreshOpened() }
        }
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
