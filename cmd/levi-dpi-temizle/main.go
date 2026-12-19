//go:build darwin

// levi-dpi-temizle, levi-dpi çökerse ya da zorla kapatılırsa geride kalan
// sistem proxy ayarını geri alır; yoksa internet çalışmaz. Mac uygulaması onu
// bir LaunchAgent olarak kurar, launchd oturum açılışında ve her 15 saniyede
// bir çalıştırır. Her çalışmada bir kez bakar ve çıkar.
package main

import (
	"log"

	"levi-dpi/desktop"
	"levi-dpi/sysproxy"
)

func main() {
	ok, err := desktop.Recover()
	switch {
	case err != nil:
		log.Printf("proxy ayarı geri alınamadı: %v", err)
	case ok:
		log.Printf("levi-dpi çalışmıyordu, proxy ayarı geri alındı")
	}
	// Uygulama silindiyse ve geri alınacak ayar kalmadıysa kendini kaldır.
	if !sysproxy.Active() && desktop.CleanerOrphaned() {
		desktop.UninstallCleaner()
	}
}
