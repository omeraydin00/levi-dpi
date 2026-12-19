package sysproxy

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// lock, ayarı değiştiren süreçler (tepsi uygulaması ve komut satırı)
// arasında dosya kilidi alır ve kilidi bırakan fonksiyonu döner. Kilit
// alınamazsa kilitsiz devam eder.
func lock() func() {
	p, err := statePath()
	if err != nil {
		return func() {}
	}
	f, err := os.OpenFile(filepath.Join(filepath.Dir(p), "kilit"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	h := windows.Handle(f.Fd())
	if windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, new(windows.Overlapped)) != nil {
		f.Close()
		return func() {}
	}
	return func() {
		windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped))
		f.Close()
	}
}
