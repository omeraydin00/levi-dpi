//go:build !windows

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Sistem ayarını yapan oturum açık kaldığı sürece bu dosyada paylaşımlı bir
// kilit tutar. Kilidi işletim sistemi ancak süreç kapanınca bırakır; uyku
// sırasında donmuş ya da yoğunluktan geç cevap veren bir süreç kilidi
// tutmaya devam eder. Temizleyici port yerine önce buna bakar.
func ownerFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "levi-dpi")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "oturum-kilidi"), nil
}

// holdOwner, oturum kilidini alır ve bırakan fonksiyonu döner.
func holdOwner() func() {
	p, err := ownerFile()
	if err != nil {
		return func() {}
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_SH) != nil {
		f.Close()
		return func() {}
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}

// ownerAlive, oturum kilidini tutan bir süreç olup olmadığını söyler.
func ownerAlive() bool {
	p, err := ownerFile()
	if err != nil {
		return false
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return false
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return false
	}
	return errors.Is(err, syscall.EWOULDBLOCK)
}
