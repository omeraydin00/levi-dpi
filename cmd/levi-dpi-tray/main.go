// levi-dpi-tray, menü çubuğunda (Windows'ta sistem tepsisinde) duran
// aç/kapat düğmesidir.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"

	"levi-dpi/desktop"
	"levi-dpi/sysproxy"
)

type app struct {
	mu      sync.Mutex
	session *desktop.Session
	lan     bool
	lastErr string

	mStatus *systray.MenuItem
	mToggle *systray.MenuItem
	mLAN    *systray.MenuItem
	mAddr   *systray.MenuItem
}

func main() {
	a := &app{}
	systray.Run(a.ready, a.exit)
}

func (a *app) ready() {
	systray.SetTooltip("levi-dpi")
	a.mStatus = systray.AddMenuItem("Kapalı", "")
	a.mStatus.Disable()
	a.mToggle = systray.AddMenuItem("Aç", "")
	systray.AddSeparator()
	a.mLAN = systray.AddMenuItemCheckbox("Aynı Wi-Fi'daki telefonlara da aç", "", false)
	a.mAddr = systray.AddMenuItem("", "")
	a.mAddr.Disable()
	a.mAddr.Hide()
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Çıkış", "")

	// Önceki çalıştırma düzgün kapanmadıysa kalan ayarı temizle.
	sysproxy.Disable()
	a.start()
	a.render()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	tick := time.NewTicker(2 * time.Second)
	go func() {
		for {
			select {
			case <-a.mToggle.ClickedCh:
				a.mu.Lock()
				on := a.session != nil
				a.mu.Unlock()
				if on {
					a.stop()
				} else {
					a.start()
				}
				a.render()
			case <-a.mLAN.ClickedCh:
				a.mu.Lock()
				a.lan = !a.lan
				on := a.session != nil
				a.mu.Unlock()
				if on {
					a.stop()
					a.start()
				}
				a.render()
			case <-tick.C:
				a.render()
			case <-mQuit.ClickedCh:
				a.stop()
				systray.Quit()
				return
			case <-sig:
				// Çıkış geri çağrısına güvenme: ayarı önce geri al.
				a.stop()
				systray.Quit()
				return
			}
		}
	}()
}

func (a *app) exit() {
	a.stop()
}

func (a *app) start() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session != nil {
		return
	}
	s, err := desktop.Start(desktop.Config{LAN: a.lan, System: true})
	if err != nil {
		a.lastErr = err.Error()
		return
	}
	a.lastErr = ""
	a.session = s
}

func (a *app) stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == nil {
		return
	}
	if err := a.session.Stop(); err != nil {
		a.lastErr = err.Error()
	}
	a.session = nil
}

func (a *app) render() {
	a.mu.Lock()
	defer a.mu.Unlock()
	on := a.session != nil
	setIcon(on)
	if a.lan {
		a.mLAN.Check()
	} else {
		a.mLAN.Uncheck()
	}
	switch {
	case on:
		status := "Açık"
		if n := len(a.session.Engine.Learned()); n > 0 {
			status = fmt.Sprintf("Açık, %d engelli site açıldı", n)
		}
		a.mStatus.SetTitle(status)
		a.mToggle.SetTitle("Kapat")
	case a.lastErr != "":
		a.mStatus.SetTitle("Hata: " + a.lastErr)
		a.mToggle.SetTitle("Aç")
	default:
		a.mStatus.SetTitle("Kapalı")
		a.mToggle.SetTitle("Aç")
	}
	if on && a.lan {
		if ips := desktop.LANAddrs(); len(ips) > 0 {
			a.mAddr.SetTitle("Telefonda otomatik proxy: " + a.session.PACURL(ips[0]))
			a.mAddr.Show()
			return
		}
	}
	a.mAddr.Hide()
}

var iconState = -1

func setIcon(on bool) {
	state := 0
	if on {
		state = 1
	}
	if state == iconState {
		return
	}
	iconState = state
	if runtime.GOOS == "darwin" {
		// Şablon ikon: rengini menü çubuğuna göre sistem ayarlar.
		png := trayMacOff
		if on {
			png = trayMacOn
		}
		systray.SetTemplateIcon(png, png)
		return
	}
	ico := trayWinOff
	if on {
		ico = trayWinOn
	}
	systray.SetIcon(ico)
}
