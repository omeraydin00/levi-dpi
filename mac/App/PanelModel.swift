import Foundation
import SwiftUI

/// Go çekirdeğine (mac/bridge) yapılan çağrılar. Başlatma ve durdurma sistem
/// ayarını değiştirdiği için bir an sürer; ana iş parçacığında çağrılmaz.
enum Core {
    struct State: Sendable {
        var running: Bool
        var error: String?
        var needsAdmin = false
    }

    /// Çalışanı durdurur, isteniyorsa yeniden başlatır.
    static func apply(on: Bool) -> State {
        LeviStop()
        var error: String?
        if on, let raw = LeviStart() {
            error = String(cString: raw)
            free(raw)
        }
        return State(running: LeviRunning() != 0, error: error, needsAdmin: LeviNeedsAdmin() != 0)
    }

    enum HelperResult: Sendable {
        case installed
        case canceled
        case failed(String)
    }

    /// Parola penceresini açar ve ağ ayarını yapan yardımcıyı kurar.
    static func installHelper() -> HelperResult {
        guard let path = Bundle.main.path(forResource: "levi-dpi-temizle", ofType: nil) else {
            return .failed("uygulama eksik, yeniden indir")
        }
        let src = strdup(path)
        defer { free(src) }
        guard let raw = LeviInstallHelper(src) else { return .installed }
        let err = take(raw)
        return err.isEmpty ? .canceled : .failed(err)
    }

    /// Mac açılınca başlatmayı açar ya da kapatır; hata varsa metnini döner.
    static func setAutostart(_ on: Bool) -> String? {
        let app = strdup(Location.appPath)
        defer { free(app) }
        guard let raw = LeviSetAutostart(app, on ? 1 : 0) else { return nil }
        return take(raw)
    }

    enum UpdateResult: Sendable {
        case newer(String)
        case upToDate
        case failed
    }

    /// GitHub'daki son sürüme bakar. Ağ isteği yapar.
    static func checkUpdate(current: String) -> UpdateResult {
        let cur = strdup(current)
        defer { free(cur) }
        guard let raw = LeviCheckUpdate(cur) else { return .failed }
        let tag = take(raw)
        return tag.isEmpty ? .upToDate : .newer(tag)
    }

    /// Yeni sürümü indirip doğrular ve kapanınca yerine konacak biçimde
    /// hazırlar; hata varsa metnini döner. Ağ isteği yapar.
    static func installUpdate(tag: String, current: String) -> String? {
        let app = strdup(Bundle.main.bundlePath), cur = strdup(current), t = strdup(tag)
        defer { free(app); free(cur); free(t) }
        if let raw = LeviPrepareUpdate(app, cur) { return take(raw) }
        if let raw = LeviApplyUpdate(app, t) { return take(raw) }
        return nil
    }

    /// Çakışabilecek başka bir DPI aracı varsa onu anlatan metin.
    static func conflict() -> String? {
        let note = take(LeviConflict())
        return note.isEmpty ? nil : note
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
    /// Bu Mac ağ ayarı için yönetici izni istiyor, izin henüz verilmedi.
    @Published var needsAdmin = false
    @Published var autostart = false
    /// GitHub'da daha yeni bir sürüm varsa etiketi (ör. "v0.2.2").
    @Published var newVersion: String?
    @Published var updating = false
    /// "Güncellemeyi denetle" düğmesinin durumu.
    enum CheckState { case idle, checking, upToDate, failed }
    @Published var checkState = CheckState.idle
    private var lastCheck: Date?
    /// Güncellemeyle ilgili kısa bilgi (ör. geri alınan güncelleme). Panelin
    /// altında gösterilir; levi-dpi'nin çalışmasıyla ilgili değildir.
    @Published var updateNote: String?
    /// Bilgisayarda levi-dpi ile çakışabilecek başka bir DPI aracı varsa
    /// onu anlatan kısa metin.
    @Published var conflict: String?
    /// Açılamayıp geri alınan sürüm. Bu sürüm uygulama içinden bir daha
    /// önerilmez; yerine indirme sayfası gösterilir.
    @Published private(set) var failedVersion = UserDefaults.standard.string(forKey: PanelModel.failedKey)
    private static let failedKey = "acilamayanSurum"

    /// Yeni sürüm uygulama içinden kurulabilir mi?
    var canInstallUpdate: Bool {
        guard let tag = newVersion else { return false }
        return tag != failedVersion
    }

    /// Güncelleme açılamayıp geri alındıysa çağrılır.
    func updateFailed(_ tag: String) {
        UserDefaults.standard.set(tag, forKey: Self.failedKey)
        failedVersion = tag
        updateNote = "\(tag) açılamadı, önceki sürüme dönüldü."
    }

    /// Açık/kapalı değişince çağrılır (menü çubuğu ikonu için).
    var onChange: ((Bool) -> Void)?
    /// İzin verilince çağrılır: parola penceresi açılınca panel kapandığı için
    /// yeniden gösterilir.
    var onGranted: (() -> Void)?

    private var timer: Timer?
    private var updateTimer: Timer?
    private static let autostartKey = "macAcilincaBaslat"

    init() {
        timer = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.refreshOpened() }
        }
        setUpAutostart()
        // Yeni sürüme açılıştan kısa süre sonra, sonra altı saatte bir bakılır.
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 10_000_000_000)
            self.checkUpdate()
        }
        updateTimer = Timer.scheduledTimer(withTimeInterval: 6 * 3600, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.checkUpdate() }
        }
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

    /// "Güncelle" düğmesi: yeni sürümü indirir, doğrular, uygulamayı kapatıp
    /// yenisini açar. Olmazsa nedenini gösterip indirme sayfasını açar.
    func installUpdate() {
        guard let tag = newVersion, canInstallUpdate, !updating else { return }
        updating = true
        let current = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
        Task.detached(priority: .userInitiated) {
            let err = Core.installUpdate(tag: tag, current: current)
            await MainActor.run {
                if let err {
                    self.updating = false
                    self.updateNote = "Güncellenemedi: \(err). İndirme sayfası açıldı."
                    if let url = URL(string: "https://github.com/omeraydin00/levi-dpi/releases/latest") {
                        NSWorkspace.shared.open(url)
                    }
                    return
                }
                NSApp.terminate(nil)
            }
        }
    }

    /// Başka bir DPI aracına bakar: açılırken ve panel her açıldığında.
    func checkConflict() {
        Task.detached(priority: .utility) {
            let note = Core.conflict()
            await MainActor.run {
                if note != self.conflict { self.conflict = note }
            }
        }
    }

    /// Son bakıştan bu yana on dakika geçtiyse yeniden bakar; panel her
    /// açıldığında çağrılır.
    func checkUpdateIfStale() {
        if let last = lastCheck, Date().timeIntervalSince(last) < 600 { return }
        checkUpdate()
    }

    /// GitHub'daki son sürüme bakar. manual ise (düğmeyle) sonuç panelde
    /// birkaç saniye gösterilir.
    func checkUpdate(manual: Bool = false) {
        guard checkState != .checking else { return }
        if manual { checkState = .checking }
        lastCheck = Date()
        let current = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
        Task.detached(priority: manual ? .userInitiated : .utility) {
            let result = Core.checkUpdate(current: current)
            await MainActor.run { self.finishCheck(result, manual: manual) }
        }
    }

    private func finishCheck(_ result: Core.UpdateResult, manual: Bool) {
        switch result {
        case .newer(let tag):
            newVersion = tag
            checkState = .idle
            return
        case .upToDate:
            newVersion = nil
            checkState = manual ? .upToDate : .idle
        case .failed:
            // Bakılamadıysa önceden bulunan sürüm silinmez.
            checkState = manual ? .failed : .idle
        }
        guard manual else { return }
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 4_000_000_000)
            if self.checkState != .checking { self.checkState = .idle }
        }
    }

    func turnOn() {
        apply(on: true)
    }

    func toggle() {
        if needsAdmin && !isOn {
            grantAccess()
        } else {
            apply(on: !isOn)
        }
    }

    /// "İzin ver" düğmesi: parola bir kez sorulur, sonra levi-dpi açılır.
    func grantAccess() {
        guard !busy else { return }
        busy = true
        errorText = nil
        Task.detached(priority: .userInitiated) {
            let result = Core.installHelper()
            await MainActor.run {
                self.busy = false
                switch result {
                case .installed:
                    self.apply(on: true)
                    self.onGranted?()
                case .canceled: break
                case .failed(let err): self.errorText = err
                }
            }
        }
    }

    private func apply(on: Bool) {
        guard !busy else { return }
        busy = true
        Task.detached(priority: .userInitiated) {
            let state = Core.apply(on: on)
            await MainActor.run { self.finish(state) }
        }
    }

    private func finish(_ state: Core.State) {
        busy = false
        if state.running { checkConflict() }
        needsAdmin = state.needsAdmin
        errorText = state.needsAdmin ? nil : state.error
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
