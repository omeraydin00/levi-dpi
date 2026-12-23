package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"levi-dpi/sysproxy"
)

const (
	helperLabel = "app.levidpi.yardimci"
	helperTools = "/Library/PrivilegedHelperTools"
	helperBin   = helperTools + "/" + helperLabel
	helperPlist = "/Library/LaunchDaemons/" + helperLabel + ".plist"
	helperDir   = "/Library/Application Support/levi-dpi"
	helperSock  = "/var/run/" + helperLabel + ".sock"

	// helperRequirement, yayınlanan yardımcının imza koşuludur. Root olarak
	// kurulmadan önce kopyası buna göre doğrulanır.
	helperRequirement = `=identifier "levi-dpi-temizle" and anchor apple generic and certificate leaf[subject.OU] = "W5526CDAHN"`
	ownTeam           = `=anchor apple generic and certificate leaf[subject.OU] = "W5526CDAHN"`
)

// ErrCanceled, kullanıcı parola penceresini kapatınca döner.
var ErrCanceled = errors.New("izin verilmedi")

func dialHelper(port int, logf func(string, ...any)) (*helperConn, error) {
	return connectHelper(helperSock, port, helperAppPath(), 3*time.Second, logf)
}

// helperAppPath, yardımcının uygulama silinince kendini kaldırabilmesi için
// bakacağı yoldur; temizleyicinin kaydındakiyle aynıdır.
func helperAppPath() string {
	p, err := cleanerFiles()
	if err != nil {
		return ""
	}
	b, _ := os.ReadFile(p.appFile)
	if strings.ContainsAny(string(b), "\r\n") {
		return ""
	}
	return string(b)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// helperScript, yardımcıyı root olarak kuran kabuk komutudur. Dosya önce
// yalnızca root'un yazabildiği klasöre kopyalanır, imzası orada doğrulanır:
// doğrulandıktan sonra değiştirilemez.
func helperScript(src string, uid int, verify bool) string {
	check := ""
	if verify {
		check = "/usr/bin/codesign --verify --strict -R " + shellQuote(helperRequirement) + ` "$t"` + "\n"
	}
	return `set -e
umask 022
/bin/mkdir -p ` + helperTools + `
t=$(/usr/bin/mktemp ` + helperTools + `/.levi-dpi.XXXXXX)
trap '/bin/rm -f "$t"' EXIT
/bin/cp ` + shellQuote(src) + ` "$t"
` + check + `/usr/sbin/chown root:wheel "$t"
/bin/chmod 755 "$t"
/bin/mv -f "$t" ` + helperBin + `
` + helperBin + ` -kur ` + strconv.Itoa(uid) + `
`
}

// InstallHelper, macOS'un yönetici parolası penceresini açar ve izin
// verilirse src'deki yardımcıyı kurar. Pencere kapanana kadar bekler.
func InstallHelper(src string) error {
	// Kendi derleyenlerin sürümü bizim sertifikamızla imzalı değildir; onda
	// imza koşulu aranmaz.
	self, err := os.Executable()
	if err != nil {
		return err
	}
	verify := exec.Command("/usr/bin/codesign", "--verify", "-R", ownTeam, self).Run() == nil
	out, err := exec.Command("/usr/bin/osascript",
		"-e", "on run argv",
		"-e", "do shell script (item 1 of argv) with prompt (item 2 of argv) with administrator privileges",
		"-e", "end run",
		helperScript(src, os.Getuid(), verify),
		"levi-dpi, engelli siteleri açmak için ağ ayarını değiştirecek. Parola yalnızca bir kez sorulur.",
	).CombinedOutput()
	if err != nil {
		if bytes.Contains(out, []byte("(-128)")) {
			return ErrCanceled
		}
		return fmt.Errorf("yardımcı kurulamadı: %s", bytes.TrimSpace(out))
	}
	// launchd yardımcıyı hemen başlatır; soket açılana kadar bekle.
	for i := 0; i < 50; i++ {
		if c, err := net.Dial("unix", helperSock); err == nil {
			c.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("yardımcı başlamadı")
}

func helperPlistData(uid int) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + helperLabel + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + helperBin + `</string>
		<string>-yardimci</string>
		<string>` + strconv.Itoa(uid) + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
</dict>
</plist>
`)
}

// SetupHelper, yardımcıyı launchd'ye tanıtır. Root olarak, kurulan
// yardımcının kendisi çağırır.
func SetupHelper(uid int) error {
	if err := os.MkdirAll(helperDir, 0o755); err != nil {
		return err
	}
	if _, err := writeIfChanged(helperPlist, helperPlistData(uid), 0o644); err != nil {
		return err
	}
	// Eskisi çalışıyorsa kapanması bir an sürebilir; o sırada bootstrap
	// başarısız olur.
	exec.Command("/bin/launchctl", "bootout", "system/"+helperLabel).Run()
	var out []byte
	var err error
	for i := 0; i < 20; i++ {
		if out, err = exec.Command("/bin/launchctl", "bootstrap", "system", helperPlist).CombinedOutput(); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("launchctl: %v: %s", err, bytes.TrimSpace(out))
}

// RunHelper, yardımcıyı çalıştırır; uid dışındaki kullanıcılar sokete
// bağlanamaz.
func RunHelper(uid int) error {
	sysproxy.StateDir = helperDir
	appFile := filepath.Join(helperDir, "uygulama-yolu")
	// Yardımcı ya da Mac beklenmedik biçimde kapandıysa ayar geride
	// kalmıştır.
	if err := sysproxy.Disable(); err != nil {
		log.Printf("önceki ayar geri alınamadı: %v", err)
	}
	os.Remove(helperSock)
	l, err := net.Listen("unix", helperSock)
	if err != nil {
		return err
	}
	if err := os.Chmod(helperSock, 0o600); err != nil {
		return err
	}
	if err := os.Chown(helperSock, uid, 0); err != nil {
		return err
	}
	h := &helperServer{
		enable: func(pac string) error {
			fixDNS(log.Printf)
			return sysproxy.Enable(pac)
		},
		disable: sysproxy.Disable,
		keep:    func(pac string, done <-chan struct{}) { keep(pac, done, log.Printf) },
		setApp:  func(app string) { writeIfChanged(appFile, []byte(app), 0o644) },
	}
	go h.watchApp(appFile, 10*time.Minute, uninstallHelper)
	return h.serve(l)
}

// watchApp, uygulama silinmişse yardımcıyı kaldırır. Güncellemede uygulama
// bir an yerinde olmayabilir; bu yüzden iki kontrolde de yoksa kaldırılır.
func (h *helperServer) watchApp(appFile string, every time.Duration, uninstall func()) {
	missing := 0
	for {
		time.Sleep(every)
		app, err := os.ReadFile(appFile)
		if err != nil || len(app) == 0 {
			continue
		}
		if _, err := os.Stat(string(app)); !os.IsNotExist(err) {
			missing = 0
			continue
		}
		if missing++; missing < 2 || !h.acquire() {
			continue
		}
		uninstall()
		return
	}
}

func uninstallHelper() {
	os.Remove(helperPlist)
	os.Remove(helperBin)
	os.Remove(helperSock)
	os.RemoveAll(helperDir)
	// launchd bu süreci de sonlandırır.
	exec.Command("/bin/launchctl", "bootout", "system/"+helperLabel).Run()
}
