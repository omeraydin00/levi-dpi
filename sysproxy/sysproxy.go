// Package sysproxy, işletim sisteminin otomatik proxy (PAC) ayarını açıp
// kapatır ve kapatırken eski ayarı geri yükler.
package sysproxy

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// saved, açmadan önceki ayardır. Anahtar: macOS'ta ağ servisinin adı,
// Windows'ta sabit "inet".
type saved map[string]entry

type entry struct {
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`

	// macOS: HTTP ve HTTPS proxy. PAC okumayan programlar (Discord'un
	// kurucusu gibi) bunlara bakar.
	Web    *hostPort `json:"web,omitempty"`
	Secure *hostPort `json:"secure,omitempty"`
}

type hostPort struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server"`
	Port    string `json:"port"`
}

func statePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "levi-dpi")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "onceki-proxy.json"), nil
}

func loadState() (saved, bool) {
	p, err := statePath()
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var s saved
	if json.Unmarshal(b, &s) != nil {
		return nil, false
	}
	return s, true
}

func saveState(s saved) error {
	p, err := statePath()
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(p, b, 0o644)
}

func clearState() {
	if p, err := statePath(); err == nil {
		os.Remove(p)
	}
}

// Enable, sistemin otomatik proxy adresini pacURL yapar. Önceki ayarı
// diske yazar; program beklenmedik biçimde kapansa bile Disable onu geri
// yükleyebilir.
func Enable(pacURL string) error {
	// Önceki çalıştırmadan kalmış bir kayıt varsa asıl eski ayar odur;
	// üzerine yazma.
	prev, had := loadState()
	cur, err := enable(pacURL)
	if err != nil {
		return err
	}
	if !had {
		prev = cur
	}
	return saveState(prev)
}

// Disable, Enable'dan önceki ayarı geri yükler. Kayıt yoksa bir şey yapmaz.
func Disable() error {
	prev, ok := loadState()
	if !ok {
		return nil
	}
	if err := restore(prev); err != nil {
		return err
	}
	clearState()
	return nil
}

// Active, geri yüklenmeyi bekleyen bir ayar olup olmadığını söyler.
func Active() bool {
	_, ok := loadState()
	return ok
}
