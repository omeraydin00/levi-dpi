//go:build !windows

package sysproxy

import (
	"os"
	"path/filepath"
	"syscall"
)

// lock, ayarı değiştiren süreçler (uygulama ve arka plandaki temizleyici)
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
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return func() {}
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}
