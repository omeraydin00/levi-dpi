//go:build darwin

// bridge, masaüstü oturumunu macOS uygulamasına (mac/App, Swift) C işlevleri
// olarak açar. `-buildmode=c-archive` ile derlenir; Swift tarafı üretilen
// başlık dosyasını içe aktarır. Dönen dizgileri çağıran free() ile bırakır.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"

	"levi-dpi/desktop"
	"levi-dpi/sysproxy"
	"levi-dpi/update"
)

var (
	mu      sync.Mutex
	session *desktop.Session
	lan     bool
)

func init() {
	// Uygulama sinyalle kapatılırsa sistem proxy ayarı geride kalmasın.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		LeviStop()
		os.Exit(0)
	}()
}

// LeviStart, proxy'yi başlatır ve sistem ayarını yapar. Başarılıysa NULL,
// değilse hata metnini döner.
//
//export LeviStart
func LeviStart(openToLAN C.int) *C.char {
	mu.Lock()
	defer mu.Unlock()
	if session != nil {
		return nil
	}
	// Önceki çalıştırma düzgün kapanmadıysa kalan ayarı temizle.
	sysproxy.Disable()
	s, err := desktop.Start(desktop.Config{LAN: openToLAN != 0, System: true})
	if err != nil {
		return C.CString(err.Error())
	}
	session, lan = s, openToLAN != 0
	return nil
}

// LeviStop, sistem ayarını geri alır ve proxy'yi kapatır.
//
//export LeviStop
func LeviStop() {
	mu.Lock()
	defer mu.Unlock()
	if session == nil {
		return
	}
	session.Stop()
	session = nil
}

// LeviInstallCleaner, arka plandaki temizleyiciyi kurar ya da günceller.
// Başarılıysa NULL, değilse hata metnini döner.
//
//export LeviInstallCleaner
func LeviInstallCleaner(src, app *C.char) *C.char {
	if err := desktop.InstallCleaner(C.GoString(src), C.GoString(app)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

// LeviAutostart, Mac açılınca başlatmanın açık olup olmadığını söyler.
//
//export LeviAutostart
func LeviAutostart() C.int {
	if desktop.Autostart() {
		return 1
	}
	return 0
}

// LeviSetAutostart, Mac açılınca başlatmayı açar ya da kapatır. Başarılıysa
// NULL, değilse hata metnini döner.
//
//export LeviSetAutostart
func LeviSetAutostart(app *C.char, on C.int) *C.char {
	if err := desktop.SetAutostart(C.GoString(app), on != 0); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

// LeviCheckUpdate, current'tan yeni bir sürüm varsa etiketini (ör.
// "v0.2.2"), yoksa ya da bakılamadıysa NULL döner. Ağ isteği yapar; ana iş
// parçacığında çağrılmaz.
//
//export LeviCheckUpdate
func LeviCheckUpdate(current *C.char) *C.char {
	tag, err := update.Check(context.Background(), C.GoString(current))
	if err != nil || tag == "" {
		return nil
	}
	return C.CString(tag)
}

//export LeviRunning
func LeviRunning() C.int {
	mu.Lock()
	defer mu.Unlock()
	if session != nil {
		return 1
	}
	return 0
}

// LeviOpened, bu oturumda açılan engelli siteleri satır satır döner.
//
//export LeviOpened
func LeviOpened() *C.char {
	mu.Lock()
	s := session
	mu.Unlock()
	if s == nil {
		return C.CString("")
	}
	sites := make([]string, 0)
	for site := range s.Engine.Learned() {
		sites = append(sites, site)
	}
	sort.Strings(sites)
	return C.CString(strings.Join(sites, "\n"))
}

// LeviPhoneURL, aynı ağdaki telefonların otomatik proxy alanına yazılacak
// adrestir. Ağa açık değilse boş döner.
//
//export LeviPhoneURL
func LeviPhoneURL() *C.char {
	mu.Lock()
	defer mu.Unlock()
	if session == nil || !lan {
		return C.CString("")
	}
	ips := desktop.LANAddrs()
	if len(ips) == 0 {
		return C.CString("")
	}
	return C.CString(session.PACURL(ips[0]))
}

func main() {}
