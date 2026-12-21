//go:build darwin

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// processNames, çalışan programların adlarıdır.
func processNames() []string {
	out, err := exec.Command("/bin/ps", "-axco", "comm=").Output()
	if err != nil {
		return nil
	}
	return strings.Split(string(out), "\n")
}

// leftoverTexts, eski araçların bıraktığı izlere bakılacak yerlerdir:
// arka plan servislerinin dosya adları ve paket filtresi (pf) ayarı.
// zapret ve SpoofDPI-Turkiye 443 portunu pf kuralıyla kendi programlarına
// çevirir; program yoksa o bağlantılar kopar. Hepsi şifresiz okunabilir.
func leftoverTexts() []string {
	var texts []string
	dirs := []string{"/Library/LaunchDaemons", "/Library/LaunchAgents"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Library", "LaunchAgents"))
	}
	for _, d := range dirs {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			texts = append(texts, e.Name())
		}
	}
	if b, err := os.ReadFile("/etc/pf.conf"); err == nil {
		texts = append(texts, string(b))
	}
	if entries, err := os.ReadDir("/etc/pf.anchors"); err == nil {
		for _, e := range entries {
			texts = append(texts, e.Name())
		}
	}
	return texts
}
