//go:build darwin

// levi-dpi-temizle, levi-dpi çökerse ya da zorla kapatılırsa geride kalan
// sistem proxy ayarını geri alır; yoksa internet çalışmaz. Mac uygulaması onu
// bir LaunchAgent olarak kurar, launchd oturum açılışında ve her 15 saniyede
// bir çalıştırır. Her çalışmada bir kez bakar ve çıkar.
//
// Ağ ayarı için yönetici izni isteyen Mac'lerde aynı program root olarak
// yardımcı görevini de görür (desktop/helper.go): -kur yardımcıyı launchd'ye
// tanıtır, -yardimci onu çalıştırır. İkisi de izin verilen kullanıcının
// numarasını alır.
package main

import (
	"log"
	"os"
	"strconv"

	"levi-dpi/desktop"
	"levi-dpi/sysproxy"
)

func main() {
	if len(os.Args) == 3 {
		uid, err := strconv.Atoi(os.Args[2])
		if err != nil || uid < 0 || os.Getuid() != 0 {
			log.Fatal("kullanım: levi-dpi-temizle -kur|-yardimci <uid> (root)")
		}
		switch os.Args[1] {
		case "-kur":
			err = desktop.SetupHelper(uid)
		case "-yardimci":
			err = desktop.RunHelper(uid)
		}
		if err != nil {
			log.Fatal(err)
		}
		return
	}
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
