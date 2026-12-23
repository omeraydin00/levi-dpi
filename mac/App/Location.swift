import AppKit

/// Uygulama İndirilenler'den ya da dmg'nin içinden çalıştırılınca macOS uygulamayı her
/// açılışta değişen geçici bir yoldan çalıştırır (App Translocation). O yol
/// yeniden başlatınca kaybolur: kayıtlara yazılırsa açılışta başlatma ve
/// temizleyici bozulur, güncelleme de yapılamaz. Bu yüzden kayıtlara asıl yol
/// yazılır ve uygulamayı Uygulamalar klasörüne taşımak önerilir.
enum Location {
    static let applications = URL(fileURLWithPath: "/Applications/levi-dpi.app")

    static var translocated: Bool {
        Bundle.main.bundlePath.contains("/AppTranslocation/")
    }

    /// Uygulamalar'a sürüklenmeden doğrudan dmg'nin içinden mi açıldı?
    static var onDiskImage: Bool {
        guard Bundle.main.bundlePath.hasPrefix("/Volumes/") else { return false }
        let values = try? Bundle.main.bundleURL.resourceValues(forKeys: [.volumeIsReadOnlyKey])
        return values?.volumeIsReadOnly ?? false
    }

    /// Kayıtlara yazılacak kalıcı yol.
    static var appPath: String {
        if translocated, let url = originalURL() { return url.path }
        return Bundle.main.bundlePath
    }

    /// Geçici yoldan çalışırken uygulamanın asıl yeri (ör. İndirilenler).
    static func originalURL() -> URL? {
        typealias Original = @convention(c) (CFURL, UnsafeMutablePointer<Unmanaged<CFError>?>?) -> Unmanaged<CFURL>?
        guard let lib = dlopen("/System/Library/Frameworks/Security.framework/Security", RTLD_LAZY),
              let sym = dlsym(lib, "SecTranslocateCreateOriginalPathForURL") else { return nil }
        let original = unsafeBitCast(sym, to: Original.self)
        guard let url = original(Bundle.main.bundleURL as CFURL, nil)?.takeRetainedValue() else { return nil }
        return url as URL
    }

    /// Geçici yoldan çalışıyorsa taşımayı önerir. Taşındıysa yeni yerden
    /// açılması ayarlanmıştır, uygulama kapanmalıdır; o zaman true döner.
    @MainActor
    static func offerMove() -> Bool {
        guard translocated || onDiskImage else { return false }
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.messageText = "levi-dpi'yi Uygulamalar klasörüne taşıyayım mı?"
        alert.informativeText = "Uygulamalar klasöründen açılmadığı için Mac açılınca başlatma ve güncelleme düzgün çalışmaz. Taşıyınca levi-dpi yeniden açılır."
        alert.addButton(withTitle: "Taşı")
        alert.addButton(withTitle: "Şimdi değil")
        guard alert.runModal() == .alertFirstButtonReturn else { return false }
        if let err = move() {
            let fail = NSAlert()
            fail.messageText = "Taşınamadı"
            fail.informativeText = "\(err)\n\nlevi-dpi'yi Finder'da Uygulamalar klasörüne kendin sürükleyip oradan açabilirsin."
            fail.runModal()
            return false
        }
        return true
    }

    private static func move() -> String? {
        let fm = FileManager.default
        let dst = applications
        // Uygulamalar'daki eski kopya açıksa önce kapanır.
        for app in NSRunningApplication.runningApplications(withBundleIdentifier: Bundle.main.bundleIdentifier ?? "")
        where app != .current && app.bundleURL?.standardizedFileURL == dst.standardizedFileURL {
            app.terminate()
            for _ in 0..<50 where !app.isTerminated { Thread.sleep(forTimeInterval: 0.1) }
        }
        do {
            if fm.fileExists(atPath: dst.path) {
                try fm.trashItem(at: dst, resultingItemURL: nil)
            }
            try fm.copyItem(at: Bundle.main.bundleURL, to: dst)
        } catch {
            return error.localizedDescription
        }
        // Kullanıcı açmayı zaten onayladı; kopya yeniden geçici yola
        // alınmasın diye karantina işareti kaldırılır.
        let xattr = Process()
        xattr.executableURL = URL(fileURLWithPath: "/usr/bin/xattr")
        xattr.arguments = ["-dr", "com.apple.quarantine", dst.path]
        try? xattr.run()
        xattr.waitUntilExit()
        if let original = originalURL() {
            try? fm.trashItem(at: original, resultingItemURL: nil)
        }
        let path = strdup(dst.path)
        defer { free(path) }
        if let raw = LeviRelaunch(path) {
            let err = String(cString: raw)
            free(raw)
            return err
        }
        return nil
    }
}
