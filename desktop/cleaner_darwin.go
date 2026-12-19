package desktop

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// Temizleyici: uygulama çökerse ya da zorla kapatılırsa geride kalan sistem
// proxy ayarını geri alan küçük program (cmd/levi-dpi-temizle). Uygulama onu
// kullanıcının klasörüne kopyalar ve bir LaunchAgent olarak tanıtır; launchd
// oturum açılışında ve her 15 saniyede bir çalıştırır. Uygulamanın paketine
// bağlı olmadığı için uygulama taşınsa, güncellense ya da silinse de çalışır.
const cleanerLabel = "app.levidpi.temizleyici"

type cleanerPaths struct {
	dir, binary, appFile, plist string
}

func cleanerFiles() (cleanerPaths, error) {
	conf, err := os.UserConfigDir()
	if err != nil {
		return cleanerPaths{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return cleanerPaths{}, err
	}
	dir := filepath.Join(conf, "levi-dpi")
	return cleanerPaths{
		dir:     dir,
		binary:  filepath.Join(dir, "temizleyici"),
		appFile: filepath.Join(dir, "uygulama-yolu"),
		plist:   filepath.Join(home, "Library", "LaunchAgents", cleanerLabel+".plist"),
	}, nil
}

func xmlEscape(v string) string {
	var esc bytes.Buffer
	for _, r := range v {
		switch r {
		case '&':
			esc.WriteString("&amp;")
		case '<':
			esc.WriteString("&lt;")
		case '>':
			esc.WriteString("&gt;")
		default:
			esc.WriteRune(r)
		}
	}
	return esc.String()
}

func cleanerPlist(binary string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + cleanerLabel + `</string>
	<key>Program</key>
	<string>` + xmlEscape(binary) + `</string>
	<key>RunAtLoad</key>
	<true/>
	<key>StartInterval</key>
	<integer>15</integer>
	<key>ProcessType</key>
	<string>Background</string>
	<key>LowPriorityIO</key>
	<true/>
</dict>
</plist>
`)
}

// writeIfChanged, dosya farklıysa yazar ve değişip değişmediğini döner.
func writeIfChanged(name string, data []byte, perm os.FileMode) (bool, error) {
	if old, err := os.ReadFile(name); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	tmp := name + ".yeni"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return false, err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		os.Remove(tmp)
		return false, err
	}
	if err := os.Rename(tmp, name); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return true, nil
}

func launchDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func cleanerLoaded() bool {
	return exec.Command("/bin/launchctl", "print", launchDomain()+"/"+cleanerLabel).Run() == nil
}

// InstallCleaner, src'deki temizleyiciyi kopyalar ve LaunchAgent olarak
// tanıtır. app, uygulamanın paket yoludur; temizleyici uygulama silinince
// kendini kaldırmak için ona bakar. Her açılışta çağrılabilir: bir şey
// değişmediyse dokunmaz.
func InstallCleaner(src, app string) error {
	p, err := cleanerFiles()
	if err != nil {
		return err
	}
	bin, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.dir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.plist), 0o755); err != nil {
		return err
	}
	if _, err := writeIfChanged(p.appFile, []byte(app), 0o644); err != nil {
		return err
	}
	binChanged, err := writeIfChanged(p.binary, bin, 0o755)
	if err != nil {
		return err
	}
	plistChanged, err := writeIfChanged(p.plist, cleanerPlist(p.binary), 0o644)
	if err != nil {
		return err
	}
	if cleanerLoaded() {
		if !binChanged && !plistChanged {
			return nil
		}
		exec.Command("/bin/launchctl", "bootout", launchDomain()+"/"+cleanerLabel).Run()
	}
	if out, err := exec.Command("/bin/launchctl", "bootstrap", launchDomain(), p.plist).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// CleanerOrphaned, uygulama silinmişse true döner. Temizleyici bu durumda
// (geri alınacak ayar da yoksa) kendini ve açılışta başlatma kaydını
// kaldırır.
func CleanerOrphaned() bool {
	p, err := cleanerFiles()
	if err != nil {
		return false
	}
	app, err := os.ReadFile(p.appFile)
	if err != nil || len(app) == 0 {
		return false
	}
	_, err = os.Stat(string(app))
	return os.IsNotExist(err)
}

// UninstallCleaner, temizleyicinin dosyalarını siler ve launchd'den çıkarır.
// Temizleyicinin kendisi çağırırsa launchd onu sonlandırır; bu yüzden önce
// dosyalar silinir.
func UninstallCleaner() {
	p, err := cleanerFiles()
	if err != nil {
		return
	}
	os.Remove(p.plist)
	if sp, err := startPlist(); err == nil {
		os.Remove(sp)
	}
	os.Remove(p.binary)
	os.Remove(p.appFile)
	exec.Command("/bin/launchctl", "bootout", launchDomain()+"/"+cleanerLabel).Run()
}
