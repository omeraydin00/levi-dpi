import AppKit
import SwiftUI

/// levi-dpi macOS uygulaması: menü çubuğunda bir ikon, tıklayınca açılan
/// panel. Dock'ta görünmez (Info.plist'te LSUIElement).
@main
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate, NSPopoverDelegate {
    private let model = PanelModel()
    private let popover = NSPopover()
    private var item: NSStatusItem?

    static func main() {
        let delegate = AppDelegate()
        NSApplication.shared.delegate = delegate
        NSApplication.shared.run()
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        // İndirilenler'den açıldıysa önce Uygulamalar'a taşımayı öner.
        if !CommandLine.arguments.contains("--arka-plan"), Location.offerMove() {
            NSApp.terminate(nil)
            return
        }
        // Başka bir yerdeki kopya zaten açıksa onun paneli gösterilir; iki
        // kopya aynı anda çalışırsa biri ötekinin sistem ayarını bozar.
        if let other = NSRunningApplication.runningApplications(withBundleIdentifier: Bundle.main.bundleIdentifier ?? "")
            .first(where: { $0 != .current && !$0.isTerminated }), let url = other.bundleURL {
            if !CommandLine.arguments.contains("--arka-plan") {
                NSWorkspace.shared.openApplication(at: url, configuration: NSWorkspace.OpenConfiguration())
            }
            NSApp.terminate(nil)
            return
        }
        let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        item.button?.target = self
        item.button?.action = #selector(togglePanel)
        self.item = item

        popover.behavior = .transient
        popover.delegate = self

        model.onChange = { [weak self] on in self?.updateIcon(on) }
        model.onGranted = { [weak self] in self?.showPanel() }
        updateIcon(false)
        model.turnOn()
        Cleaner.register()
        confirmUpdate()

        // Mac açılınca kendiliğinden başlatıldıysa sessiz kal.
        if CommandLine.arguments.contains("--arka-plan") { return }

        // Açılışta paneli bir kez göster; yoksa uygulama açılmamış gibi durur.
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 400_000_000)
            self.showPanel()
        }
    }

    /// Güncellemeyle açıldıysa açıldığını bildirir; bildirim gelmezse eski
    /// sürüm geri konur. Önceki güncelleme geri alındıysa bunu söyler.
    private func confirmUpdate() {
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_000_000_000)
            let app = strdup(Bundle.main.bundlePath)
            LeviConfirmUpdate(app)
            free(app)
        }
        if let raw = LeviFailedUpdate() {
            model.updateFailed(String(cString: raw))
            free(raw)
        }
    }

    /// Uygulama zaten açıkken yeniden açılırsa paneli göster.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        showPanel()
        return false
    }

    func applicationWillTerminate(_ notification: Notification) {
        LeviStop()
    }

    @objc private func togglePanel() {
        if popover.isShown {
            popover.performClose(nil)
        } else {
            showPanel()
        }
    }

    private func showPanel() {
        guard let button = item?.button, !popover.isShown else { return }
        model.checkConflict()
        model.checkUpdateIfStale()
        // Panel her açılışta yeniden kurulur, kapanınca bırakılır: dalga
        // animasyonu ve süre sayacı panel kapalıyken işlemci harcamasın.
        if popover.contentViewController == nil {
            popover.contentViewController = NSHostingController(
                rootView: PanelView(model: model, quit: { NSApp.terminate(nil) })
            )
        }
        popover.contentSize = PanelView.size
        NSApp.activate(ignoringOtherApps: true)
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
        popover.contentViewController?.view.window?.makeKey()
    }

    func popoverDidClose(_ notification: Notification) {
        popover.contentViewController = nil
    }

    /// Menü çubuğu ikonu: uygulamadaki işaretin kendisi. Kapalıyken ok
    /// halkanın içinde ve soluk; açıkken dışarıda.
    private func updateIcon(_ on: Bool) {
        let image = NSImage(size: NSSize(width: 18, height: 18), flipped: true) { rect in
            guard let context = NSGraphicsContext.current?.cgContext else { return false }
            let mark = Mark(progress: on ? 1 : 0).path(in: rect.insetBy(dx: -6, dy: -6))
            context.addPath(mark.cgPath)
            context.setFillColor(NSColor.black.withAlphaComponent(on ? 1 : 0.5).cgColor)
            context.fillPath()
            return true
        }
        image.isTemplate = true
        item?.button?.image = image
        item?.button?.toolTip = on ? "levi-dpi: açık" : "levi-dpi: kapalı"
    }
}
