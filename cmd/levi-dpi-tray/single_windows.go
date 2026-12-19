//go:build windows

package main

import (
	"errors"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/windows"
)

// acquireSingle, programın tek kopya çalışmasını sağlar. İkinci kopya,
// portu alamadığı gibi ilkinin proxy ayarını da silerdi. Başka bir kopya
// çalışıyorsa ok=false döner.
func acquireSingle() (release func(), ok bool) {
	// "Yönetici olarak yeniden başlat" yeni kopyayı, eskisi kapanırken
	// açar; ona kapanacak kadar süre tanınır.
	var deadline time.Time
	if slices.Contains(os.Args[1:], elevatedFlag) {
		deadline = time.Now().Add(5 * time.Second)
	}
	name, _ := windows.UTF16PtrFromString(`Local\levi-dpi-tepsi`)
	for {
		h, err := windows.CreateMutex(nil, false, name)
		if err == nil {
			return func() { windows.CloseHandle(h) }, true
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		// Yönetici olarak çalışan kopyanın kilidi izinsiz açılamaz.
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return func() {}, true
		}
		if !time.Now().Before(deadline) {
			return nil, false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func showAlreadyRunning() {
	text, _ := windows.UTF16PtrFromString("levi-dpi zaten çalışıyor. Saatin yanındaki simgesine sağ tıkla.")
	title, _ := windows.UTF16PtrFromString("levi-dpi")
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONINFORMATION)
}
