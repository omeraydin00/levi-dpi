package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"levi-dpi/desktop"
	"levi-dpi/divert"
	"levi-dpi/sysproxy"
)

// Kurulum programının (packaging/windows/levi-dpi.iss) çağırdığı işler.
const (
	setupAutostartOn  = "--acilis-ac"
	setupAutostartOff = "--acilis-kapat"
	setupCleanUp      = "--temizle"
)

// setupCommand, program kurulum programından çağrıldıysa istenen işi yapar;
// ok=false ise normal açılış sürer.
func setupCommand(args []string) (code int, ok bool) {
	if len(args) != 1 {
		return 0, false
	}
	var err error
	switch args[0] {
	case setupAutostartOn:
		err = setAutostart(true)
	case setupAutostartOff:
		err = setAutostart(false)
	case setupCleanUp:
		err = cleanUp()
	default:
		return 0, false
	}
	if err != nil {
		return 1, true
	}
	return 0, true
}

// installed, çalışan kopyanın kurulum programının koyduğu kopya olup
// olmadığını söyler.
func installed() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir, err := divert.InstallDir()
	return err == nil && strings.EqualFold(filepath.Dir(exe), dir)
}

// setAutostart, açılış görevini kurar ya da siler. Görev programı yönetici
// yetkisiyle başlattığı için yalnızca Program Files'taki kopyaya kurulur:
// masaüstündeki bir exe'yi herhangi bir program değiştirebilir ve sonraki
// açılışta yönetici olurdu.
func setAutostart(on bool) error {
	if on && !installed() {
		return errors.New("açılışta başlatma yalnızca kurulu kopyada çalışır")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return desktop.SetAutostart(exe, on)
}

// cleanUp, program kaldırılırken bilgisayarda bıraktığı izleri siler.
func cleanUp() error {
	_, proxyErr := desktop.Recover()
	err := errors.Join(proxyErr, setAutostart(false), divert.CleanUp())

	os.Remove(filepath.Join(logDir(), "levi-dpi.log"))
	os.Remove(filepath.Join(logDir(), "acilista-baslat")) // 0.2.8 ve öncesi
	os.Remove(logDir())
	// Geri alınmayı bekleyen bir ayar kaldıysa (ör. komut satırı hâlâ açık)
	// kaydı silinmez.
	if base, err := os.UserConfigDir(); err == nil && !sysproxy.Active() {
		dir := filepath.Join(base, "levi-dpi")
		os.Remove(filepath.Join(dir, "oturum-portu"))
		os.Remove(filepath.Join(dir, "kilit"))
		os.Remove(dir)
	}
	return err
}

// onQuitRequest, kurulum programı programın kapanmasını isteyince quit'i
// çağırır. Süreç zorla kapatılsaydı proxy ayarı geri alınmazdı.
func onQuitRequest(quit func()) {
	name, _ := windows.UTF16PtrFromString(`Local\levi-dpi-kapan`)
	h, err := windows.CreateEvent(nil, 1, 0, name)
	if h == 0 {
		return
	}
	if err != nil {
		// Olay önceden varsa eski bir istekten açık kalmış olabilir.
		windows.ResetEvent(h)
	}
	go func() {
		if s, err := windows.WaitForSingleObject(h, windows.INFINITE); err == nil && s == windows.WAIT_OBJECT_0 {
			quit()
		}
	}()
}
