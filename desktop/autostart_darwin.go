package desktop

import (
	"os"
	"path/filepath"
)

// Açılışta başlatma: oturum açılınca launchd uygulamayı `open` ile açar.
// --arka-plan bayrağıyla açılan uygulama paneli göstermez.
const startLabel = "app.levidpi.baslat"

func startPlist() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", startLabel+".plist"), nil
}

func startPlistData(app string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + startLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>/usr/bin/open</string>
		<string>` + xmlEscape(app) + `</string>
		<string>--args</string>
		<string>--arka-plan</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`)
}

// Autostart, açılışta başlatmanın açık olup olmadığını söyler.
func Autostart() bool {
	p, err := startPlist()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// SetAutostart, açılışta başlatmayı açar ya da kapatır. app, uygulamanın
// paket yoludur; uygulama taşınırsa her açılışta yeniden yazılır. Kayıt
// launchd'ye hemen verilmez (verilirse uygulamayı şimdi açar); bir sonraki
// oturum açılışında okunur.
func SetAutostart(app string, on bool) error {
	p, err := startPlist()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	_, err = writeIfChanged(p, startPlistData(app), 0o644)
	return err
}
