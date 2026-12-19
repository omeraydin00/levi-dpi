import Foundation

/// Uygulama çökerse ya da zorla kapatılırsa sistem proxy ayarı geride kalır
/// ve internet çalışmaz. Paketteki levi-dpi-temizle bunu geri alır; burada
/// kullanıcının klasörüne kopyalanıp LaunchAgent olarak kurulur. Şifre
/// gerekmez; bir şey değişmediyse dokunulmaz.
enum Cleaner {
    static func register() {
        guard let src = Bundle.main.path(forResource: "levi-dpi-temizle", ofType: nil) else { return }
        let app = Bundle.main.bundlePath
        DispatchQueue.global(qos: .utility).async {
            let cSrc = strdup(src), cApp = strdup(app)
            defer { free(cSrc); free(cApp) }
            if let err = LeviInstallCleaner(cSrc, cApp) {
                NSLog("levi-dpi: temizleyici kurulamadı: \(String(cString: err))")
                free(err)
            }
        }
    }
}
