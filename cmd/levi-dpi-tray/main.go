// levi-dpi-tray, menü çubuğunda (Windows'ta sistem tepsisinde) duran
// aç/kapat düğmesidir.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"

	"levi-dpi/desktop"
	"levi-dpi/divert"
	"levi-dpi/update"
)

// version, derlemede Makefile'daki VERSION ile doldurulur.
var version = "dev"

type app struct {
	mu      sync.Mutex
	session *desktop.Session
	deep    *divert.Runner
	deepErr string
	lastErr string
	logPath string
	logger  *log.Logger
	// autostart, Windows açılınca başlatma görevinin durumu. Her çizimde
	// schtasks çalıştırmamak için burada tutulur.
	autostart bool
	newTag    string
	// updating, güncelleme sürerken menüde ne yapıldığını söyler; boşsa
	// güncelleme yok. updateFailed, son denemenin kurulamadığını söyler.
	updating     string
	updateFailed bool
	// conflict, levi-dpi ile çakışabilecek başka bir DPI aracını anlatır
	// (ör. GoodbyeDPI açık); yoksa boş.
	conflict string
	// checkNote, "Güncellemeyi denetle" tıklandıktan sonra birkaç saniye
	// gösterilen sonuçtur ("Güncel" gibi); boşsa düğmenin kendi yazısı.
	checkNote string

	mStatus *systray.MenuItem
	mDeep   *systray.MenuItem
	mAdmin  *systray.MenuItem
	mClash  *systray.MenuItem
	mToggle *systray.MenuItem
	mStart  *systray.MenuItem
	mUpdate *systray.MenuItem
	mCheck  *systray.MenuItem
}

func main() {
	if code, ok := setupCommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	release, ok := acquireSingle()
	if !ok {
		showAlreadyRunning()
		return
	}
	// Windows'ta Discord gibi sistem proxy ayarına uymayan uygulamalar için
	// sürücü gerekiyor; o da yönetici izni ister.
	if shouldElevate() {
		// Yönetici kopyası kilidi alabilsin.
		release()
		if relaunchAsAdmin() == nil {
			return
		}
		if release, ok = acquireSingle(); !ok {
			showAlreadyRunning()
			return
		}
	}
	defer release()
	a := &app{updateFailed: updateFailedArg(os.Args[1:])}
	a.openLog()
	if a.updateFailed {
		a.logf("güncelleme kurulamadı, eski sürümle devam ediliyor")
	}
	systray.Run(a.ready, a.exit)
}

// openLog, günlüğü dosyaya yazar. Bir sorun olduğunda kullanıcı bu dosyayı
// gönderebilir.
func (a *app) openLog() {
	dir := logDir()
	os.MkdirAll(dir, 0o755)
	a.logPath = filepath.Join(dir, "levi-dpi.log")
	if st, err := os.Stat(a.logPath); err == nil && st.Size() > 2<<20 {
		os.Remove(a.logPath)
	}
	f, err := os.OpenFile(a.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		a.logger = log.New(os.Stderr, "", log.LstdFlags)
		return
	}
	a.logger = log.New(f, "", log.LstdFlags)
	a.logger.Printf("levi-dpi başladı (%s, yönetici: %v)", runtime.GOOS, divert.IsAdmin())
}

func (a *app) logf(format string, args ...any) { a.logger.Printf(format, args...) }

func (a *app) ready() {
	systray.SetTooltip("levi-dpi")
	a.mStatus = systray.AddMenuItem("Kapalı", "")
	a.mStatus.Disable()
	a.mDeep = systray.AddMenuItem("", "")
	a.mDeep.Disable()
	a.mDeep.Hide()
	a.mAdmin = systray.AddMenuItem("Yönetici olarak yeniden başlat", "")
	a.mAdmin.Hide()
	a.mClash = systray.AddMenuItem("", "")
	a.mClash.Disable()
	a.mClash.Hide()
	a.mToggle = systray.AddMenuItem("Aç", "")
	systray.AddSeparator()
	a.mStart = systray.AddMenuItemCheckbox("Windows açılınca başlat", "", false)
	if !installed() {
		a.mStart.Hide()
	}
	systray.AddSeparator()
	a.mUpdate = systray.AddMenuItem("", "")
	a.mUpdate.Hide()
	a.mCheck = systray.AddMenuItem("", "")
	mLog := systray.AddMenuItem("Günlüğü aç", "")
	mQuit := systray.AddMenuItem("Çıkış", "")

	// Önceki çalıştırma düzgün kapanmadıysa kalan ayarı temizle. Ayarı
	// yapan program hâlâ çalışıyorsa (ör. komut satırı) dokunulmaz.
	desktop.Recover()
	a.start()
	a.setUpAutostart()
	a.render()
	go a.watchUpdates()
	go a.watchConflicts()
	go a.cleanUpdate()
	onQuitRequest(func() {
		a.logf("kurulum programı için kapanıyor")
		a.stop()
		systray.Quit()
	})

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
			case <-a.mAdmin.ClickedCh:
				// Yeni kopya başlamadan önce bu kopya portu ve ayarı bırakır.
				a.stop()
				if err := relaunchAsAdmin(); err != nil {
					a.logf("yönetici olarak başlatılamadı: %v", err)
					a.start()
					a.render()
					continue
				}
				systray.Quit()
				return
			case <-a.mStart.ClickedCh:
				a.mu.Lock()
				want := !a.autostart
				a.mu.Unlock()
				a.applyAutostart(want)
				a.render()
			case <-a.mUpdate.ClickedCh:
				a.updateClicked()
			case <-a.mCheck.ClickedCh:
				go a.checkNow()
			case <-mLog.ClickedCh:
				openFile(a.logPath)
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

// setUpAutostart, açılış görevinin durumunu okur. Görev burada kurulmaz;
// onu kullanıcı kurulumda ya da menüden açar. Açıksa, eski bir sürümün
// görevi başka bir kopyayı gösteriyor olabileceği için yeniden yazılır.
func (a *app) setUpAutostart() {
	if !installed() {
		return
	}
	on := desktop.Autostart()
	if on && divert.IsAdmin() {
		a.applyAutostart(true)
		return
	}
	a.mu.Lock()
	a.autostart = on
	a.mu.Unlock()
}

func (a *app) applyAutostart(on bool) {
	if err := setAutostart(on); err != nil {
		a.logf("açılışta başlatma ayarlanamadı: %v", err)
	}
	state := desktop.Autostart()
	a.mu.Lock()
	a.autostart = state
	a.mu.Unlock()
}

// watchUpdates, GitHub'da yeni sürüm olup olmadığına açılıştan kısa süre
// sonra, sonra altı saatte bir bakar. Bakılamazsa (bilgisayar açılırken
// internet henüz gelmemiş olabilir) bir dakika sonra, sonra giderek
// seyrekleşerek yeniden dener.
func (a *app) watchUpdates() {
	const every = 6 * time.Hour
	retry := time.Minute
	time.Sleep(10 * time.Second)
	for {
		wait := every
		tag, err := update.Check(context.Background(), version)
		if err != nil {
			a.logf("yeni sürüme bakılamadı: %v", err)
			wait = retry
			retry = min(2*retry, every)
		} else {
			retry = time.Minute
			if tag != "" {
				a.mu.Lock()
				a.newTag = tag
				a.mu.Unlock()
				a.render()
			}
		}
		time.Sleep(wait)
	}
}

// updateClicked, "Yeni sürüm var" tıklanınca güncellemeyi başlatır. Program
// kendini güncelleyemiyorsa (kurulu kopya değilse, yönetici değilse ya da az
// önce denenip olmadıysa) indirme sayfasını açar.
func (a *app) updateClicked() {
	a.mu.Lock()
	tag := a.newTag
	busy := a.updating != ""
	self := canUpdate() && !a.updateFailed
	if !busy {
		a.updateFailed = false
		if self {
			a.updating = "indiriliyor"
		}
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.render()
	if !self {
		openURL(update.Page(tag))
		return
	}
	go func() {
		// Güncelleme olursa kurulum programı bu programı kapatır ve
		// buradan dönülmez.
		err := installUpdate(func() {
			a.mu.Lock()
			a.updating = "kuruluyor"
			a.mu.Unlock()
			a.render()
		})
		a.logf("güncellenemedi: %v", err)
		a.mu.Lock()
		a.updating = ""
		a.updateFailed = true
		a.mu.Unlock()
		a.render()
	}()
}

// cleanUpdate, önceki güncellemenin kurulum dosyasını siler. Program açılırken
// kurulum programı henüz kapanmamış olabilir.
func (a *app) cleanUpdate() {
	if !canUpdate() {
		return
	}
	time.Sleep(30 * time.Second)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.updating == "" {
		cleanStaging()
	}
}

// watchConflicts, yarım dakikada bir GoodbyeDPI gibi başka bir DPI
// aracının çalışıp çalışmadığına bakar; ikisi aynı sürücüyü kullanır.
func (a *app) watchConflicts() {
	for {
		note := desktop.Conflict()
		a.mu.Lock()
		changed := note != a.conflict
		a.conflict = note
		a.mu.Unlock()
		if changed {
			if note != "" {
				a.logf("%s", note)
			}
			a.render()
		}
		time.Sleep(30 * time.Second)
	}
}

// checkNow, "Güncellemeyi denetle" tıklanınca GitHub'a hemen bakar.
func (a *app) checkNow() {
	a.mu.Lock()
	if a.checkNote == "Bakılıyor" {
		a.mu.Unlock()
		return
	}
	a.checkNote = "Bakılıyor"
	a.mu.Unlock()
	a.render()

	tag, err := update.Check(context.Background(), version)
	note := "Güncel"
	if err != nil {
		a.logf("yeni sürüme bakılamadı: %v", err)
		note = "Bakılamadı, tekrar dene"
	}
	a.mu.Lock()
	if tag != "" {
		a.newTag = tag
		note = ""
	}
	a.checkNote = note
	a.mu.Unlock()
	a.render()
	if note == "" {
		return
	}
	time.Sleep(4 * time.Second)
	a.mu.Lock()
	if a.checkNote == note {
		a.checkNote = ""
	}
	a.mu.Unlock()
	a.render()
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
	s, err := desktop.Start(desktop.Config{System: true, Dial: divert.Dial, Logf: a.logf})
	if err != nil {
		a.lastErr = err.Error()
		a.logf("açılamadı: %v", err)
		return
	}
	a.lastErr = ""
	a.session = s
	a.deepErr = ""
	if runtime.GOOS == "windows" {
		d, err := divert.Start(s.Engine, a.logf)
		if err != nil {
			a.deepErr = err.Error()
			a.logf("Discord uygulaması için kip açılamadı: %v", err)
		} else {
			a.deep = d
		}
	}
}

func (a *app) stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.deep != nil {
		a.deep.Stop()
		a.deep = nil
	}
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
	if a.autostart {
		a.mStart.Check()
	} else {
		a.mStart.Uncheck()
	}
	if a.newTag != "" {
		switch {
		case a.updating != "":
			a.mUpdate.SetTitle("Yeni sürüm " + a.updating + ": " + a.newTag)
		case a.updateFailed:
			a.mUpdate.SetTitle(a.newTag + " kurulamadı, elle indirmek için tıkla")
		case canUpdate():
			a.mUpdate.SetTitle("Yeni sürüm var: " + a.newTag + ", kurmak için tıkla")
		default:
			a.mUpdate.SetTitle("Yeni sürüm var: " + a.newTag + ", indirmek için tıkla")
		}
		a.mUpdate.Show()
		a.mCheck.Hide()
	} else {
		switch a.checkNote {
		case "":
			a.mCheck.SetTitle("Güncellemeyi denetle (v" + version + ")")
		case "Güncel":
			a.mCheck.SetTitle("Güncel (v" + version + ")")
		default:
			a.mCheck.SetTitle(a.checkNote)
		}
		a.mCheck.Show()
	}
	switch {
	case on:
		status := "Açık"
		n := len(a.session.Engine.Learned())
		if a.deep != nil && a.deep.Sites() > n {
			n = a.deep.Sites()
		}
		if n > 0 {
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
	if a.conflict != "" {
		a.mClash.SetTitle(a.conflict)
		a.mClash.Show()
	} else {
		a.mClash.Hide()
	}
	// Tarayıcılar sistem proxy ayarıyla çalışır; Discord uygulaması için
	// sürücü de açılmış olmalı.
	switch {
	case !on || a.deepErr == "":
		a.mDeep.Hide()
		a.mAdmin.Hide()
	case !divert.IsAdmin():
		a.mDeep.SetTitle("Discord uygulaması için yönetici izni gerekiyor")
		a.mDeep.Show()
		a.mAdmin.Show()
	default:
		a.mDeep.SetTitle("Discord uygulaması için açılamadı: " + a.deepErr)
		a.mDeep.Show()
		a.mAdmin.Hide()
	}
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
