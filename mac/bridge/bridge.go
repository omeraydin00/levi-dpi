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
	"errors"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"levi-dpi/desktop"
	"levi-dpi/sysproxy"
	"levi-dpi/update"
)

var (
	mu      sync.Mutex
	session *desktop.Session
	// current, session'ın kilitsiz okunan kopyasıdır: panel her iki
	// saniyede bunu okur, başlatma ya da kapatma sürerken beklememeli.
	current atomic.Pointer[desktop.Session]
	// needsAdmin, son başlatma yönetici izni gerektiği için olmadıysa true.
	needsAdmin atomic.Bool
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
func LeviStart() *C.char {
	mu.Lock()
	defer mu.Unlock()
	if session != nil {
		return nil
	}
	// Önceki çalıştırma düzgün kapanmadıysa kalan ayarı temizle. Ayarı
	// yapan program hâlâ çalışıyorsa (ör. komut satırı) dokunulmaz.
	desktop.Recover()
	s, err := desktop.Start(desktop.Config{System: true})
	needsAdmin.Store(errors.Is(err, sysproxy.ErrNeedsAdmin))
	if err != nil {
		return C.CString(err.Error())
	}
	session = s
	current.Store(s)
	return nil
}

// LeviNeedsAdmin, son başlatmanın yönetici izni gerektiği için yapılamadığını
// söyler.
//
//export LeviNeedsAdmin
func LeviNeedsAdmin() C.int {
	if needsAdmin.Load() {
		return 1
	}
	return 0
}

// LeviInstallHelper, macOS'un parola penceresini açar ve ağ ayarını yönetici
// izniyle yapan yardımcıyı kurar. Kurulduysa NULL, kullanıcı vazgeçtiyse boş
// dizgi, değilse hata metnini döner. Pencere kapanana kadar bekler; ana iş
// parçacığında çağrılmaz.
//
//export LeviInstallHelper
func LeviInstallHelper(src *C.char) *C.char {
	err := desktop.InstallHelper(C.GoString(src))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, desktop.ErrCanceled):
		return C.CString("")
	}
	return C.CString(err.Error())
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
	current.Store(nil)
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
// "v0.2.2"), sürüm güncelse boş dizgi, bakılamadıysa NULL döner. Ağ isteği
// yapar; ana iş parçacığında çağrılmaz.
//
//export LeviCheckUpdate
func LeviCheckUpdate(current *C.char) *C.char {
	tag, err := update.Check(context.Background(), C.GoString(current))
	if err != nil {
		return nil
	}
	return C.CString(tag)
}

// LeviPrepareUpdate, current'tan yeni sürümü indirir, imzasını doğrular ve
// uygulamanın yanına açar. Başarılıysa NULL, değilse kullanıcıya
// gösterilecek hata metnini döner. Ağ isteği yapar; ana iş parçacığında
// çağrılmaz.
//
//export LeviPrepareUpdate
func LeviPrepareUpdate(app, current *C.char) *C.char {
	_, err := update.Prepare(context.Background(), C.GoString(app), C.GoString(current))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, update.ErrNotWritable):
		return C.CString("levi-dpi Uygulamalar klasöründe olmadığı için kendini güncelleyemiyor")
	case errors.Is(err, update.ErrNoPermission):
		return C.CString("bu kullanıcının levi-dpi'yi değiştirme izni olmadığı için kendini güncelleyemiyor")
	}
	return C.CString(err.Error())
}

// LeviApplyUpdate, uygulama kapanınca hazırlanan sürümü yerine koyacak
// betiği başlatır. Başarılıysa NULL döner; ardından uygulama kapanmalıdır.
//
//export LeviApplyUpdate
func LeviApplyUpdate(app, tag *C.char) *C.char {
	if err := update.Apply(C.GoString(app), C.GoString(tag)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

// LeviConfirmUpdate, güncellenen uygulamanın açıldığını bildirir; bildirim
// gelmezse eski sürüm geri konur.
//
//export LeviConfirmUpdate
func LeviConfirmUpdate(app *C.char) {
	update.Confirm(C.GoString(app))
}

// LeviRelaunch, uygulama kapanınca app'i açar. Başarılıysa NULL, değilse
// hata metnini döner.
//
//export LeviRelaunch
func LeviRelaunch(app *C.char) *C.char {
	if err := update.Relaunch(C.GoString(app)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

// LeviFailedUpdate, son güncelleme açılamayıp geri alındıysa denenen
// sürümün etiketini, yoksa NULL döner.
//
//export LeviFailedUpdate
func LeviFailedUpdate() *C.char {
	if tag := update.Failed(); tag != "" {
		return C.CString(tag)
	}
	return nil
}

// LeviConflict, bilgisayarda levi-dpi ile çakışabilecek başka bir DPI
// aracı varsa bunu anlatan metni, yoksa NULL döner.
//
//export LeviConflict
func LeviConflict() *C.char {
	if note := desktop.Conflict(); note != "" {
		return C.CString(note)
	}
	return nil
}

//export LeviRunning
func LeviRunning() C.int {
	if current.Load() != nil {
		return 1
	}
	return 0
}

// LeviOpened, bu oturumda açılan engelli siteleri satır satır döner.
//
//export LeviOpened
func LeviOpened() *C.char {
	s := current.Load()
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

func main() {}
