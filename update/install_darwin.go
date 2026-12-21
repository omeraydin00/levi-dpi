package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Mac'te güncelleme iki adımda yapılır. Prepare yeni sürümü indirir,
// imzasını doğrular ve uygulamanın yanındaki bir klasöre açar; bu sırada
// uygulama çalışmaya devam eder. Apply, uygulama kapandıktan sonra eskisini
// yedeğe alıp yenisini yerine koyan ve açan bir betik başlatır. Yeni sürüm
// açıldığını Confirm ile bildirmezse betik eskisini geri koyar.

const (
	macAsset    = "levi-dpi-mac.zip"
	bundleID    = "app.levidpi.tray"
	stagingName = ".levi-dpi-guncelleme"
	maxDownload = 200 << 20
	// confirmWait, yeni sürümün açıldığını bildirmesi için beklenen süredir.
	// Yavaş bir Mac'te ilk açılış uzun sürebilir; başarılı güncellemede
	// betik onay gelir gelmez çıktığı için uzun tutmanın bedeli yok.
	confirmWait = 60 * time.Second
	// stagedName, zip'in içindeki paketin adıdır. Kullanıcının uygulamasının
	// adı farklı olabilir (ör. "levi-dpi 2.app"); yerine konurken o ad
	// kullanılır.
	stagedName = "levi-dpi.app"
)

// ErrNotWritable, uygulamanın bulunduğu klasöre yazılamadığında döner;
// o durumda kullanıcıya indirme sayfası gösterilir.
var ErrNotWritable = errors.New("uygulamanın klasörüne yazılamıyor")

// ErrNoPermission, uygulama ya da klasörü bu kullanıcıya yazılabilir
// olmadığında döner (ör. uygulamayı başka bir kullanıcı kurmuş).
var ErrNoPermission = errors.New("uygulamayı değiştirme izni yok")

func stagingDir(app string) string {
	return filepath.Join(filepath.Dir(app), stagingName)
}

// failedFile, güncelleme geri alındıysa eski sürümün okuyacağı nottur.
func failedFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "levi-dpi", "guncelleme-basarisiz")
}

func download(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "levi-dpi")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("indirilemedi: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("dosya beklenenden büyük")
	}
	return b, nil
}

func plistValue(app, key string) string {
	out, err := exec.Command("/usr/bin/plutil", "-extract", key, "raw", "-o", "-",
		filepath.Join(app, "Contents", "Info.plist")).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Prepare, current'tan yeni bir sürüm varsa indirir, doğrular ve app'in
// yanına açar. Hazırlanan sürümün etiketini döner.
func Prepare(ctx context.Context, app, current string) (string, error) {
	if strings.Contains(app, "/AppTranslocation/") {
		return "", ErrNotWritable
	}
	// Uygulama yerinden taşınırken hem bulunduğu klasöre hem paketin
	// kendisine yazmak gerekir.
	const writable = 2 // W_OK
	if syscall.Access(filepath.Dir(app), writable) != nil || syscall.Access(app, writable) != nil {
		return "", ErrNoPermission
	}
	dir := stagingDir(app)
	os.RemoveAll(dir)
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", ErrNoPermission
	}
	tag, err := prepare(ctx, app, current, dir)
	if err != nil {
		os.RemoveAll(dir)
	}
	return tag, err
}

func prepare(ctx context.Context, app, current, dir string) (string, error) {
	rel, err := LatestRelease(ctx)
	if err != nil {
		return "", err
	}
	if !Newer(rel.Tag, current) {
		return "", errors.New("zaten son sürüm")
	}
	zipURL, sigURL := rel.Assets[macAsset], rel.Assets[macAsset+".sig"]
	if zipURL == "" || sigURL == "" {
		return "", errors.New("bu sürüm uygulama içinden kurulamıyor")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	sig, err := download(ctx, sigURL, 4096)
	if err != nil {
		return "", err
	}
	data, err := download(ctx, zipURL, maxDownload)
	if err != nil {
		return "", err
	}
	if !Verify(data, string(sig)) {
		return "", errors.New("güncellemenin imzası doğrulanamadı")
	}
	zipPath := filepath.Join(dir, macAsset)
	if err := os.WriteFile(zipPath, data, 0o644); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "yeni")
	if b, err := exec.Command("/usr/bin/ditto", "-x", "-k", zipPath, out).CombinedOutput(); err != nil {
		return "", fmt.Errorf("açılamadı: %v: %s", err, strings.TrimSpace(string(b)))
	}
	os.Remove(zipPath)
	staged := filepath.Join(out, stagedName)
	if plistValue(staged, "CFBundleIdentifier") != bundleID {
		return "", errors.New("indirilen dosyada levi-dpi bulunamadı")
	}
	if v := plistValue(staged, "CFBundleShortVersionString"); !Newer(rel.Tag, current) || strings.TrimPrefix(rel.Tag, "v") != v {
		return "", fmt.Errorf("indirilen sürüm beklenen değil: %s", v)
	}
	if st, err := os.Stat(filepath.Join(staged, "Contents", "MacOS", "levi-dpi")); err != nil || st.Mode()&0o111 == 0 {
		return "", errors.New("indirilen uygulama eksik")
	}
	return rel.Tag, nil
}

// swapScript, uygulama kapanınca çalışır. Argümanlar: kapanması beklenen
// süreç, uygulama yolu, hazırlanan yeni sürüm, hazırlık klasörü, başarısızlık
// notu, beklenecek yarım saniye sayısı, yeni sürümün etiketi. Onay vermeyen
// sürümün süreci, programının dosyasını açık tutan süreç olarak lsof ile
// bulunur: ps'nin yazdığı yol metni Türkçe harflerde farklı Unicode
// biçiminde olabildiği için yolla karşılaştırılmaz. Süreç kapanmadan eski
// sürüm açılırsa macOS yeni bir uygulama başlatmaz, asılı olanı öne getirir.
const swapScript = `
pid="$1"; app="$2"; new="$3"; dir="$4"; fail="$5"; tries="$6"; tag="$7"
old="$dir/eski.app"
while kill -0 "$pid" 2>/dev/null; do sleep 0.2; done
if ! mv "$app" "$old"; then open "$app"; exit 1; fi
if ! mv "$new" "$app"; then mv "$old" "$app"; open "$app"; exit 1; fi
rm -f "$dir/acildi"
open "$app" --args --guncellendi
i=0
while [ "$i" -lt "$tries" ]; do
	[ -f "$dir/acildi" ] && break
	sleep 0.5
	i=$((i+1))
done
if [ -f "$dir/acildi" ]; then rm -rf "$dir"; exit 0; fi
pids=$(/usr/sbin/lsof -t -- "$app/Contents/MacOS/levi-dpi" 2>/dev/null)
alive() { for p in $pids; do kill -0 "$p" 2>/dev/null && return 0; done; return 1; }
for p in $pids; do kill "$p" 2>/dev/null; done
i=0
while [ "$i" -lt 25 ] && alive; do sleep 0.2; i=$((i+1)); done
if alive; then for p in $pids; do kill -9 "$p" 2>/dev/null; done; sleep 0.5; fi
mv "$app" "$dir/bozuk.app" 2>/dev/null || rm -rf "$app"
mv "$old" "$app"
rm -rf "$dir"
[ -n "$fail" ] && mkdir -p "$(dirname "$fail")" && printf '%s' "$tag" > "$fail"
open "$app"
`

// Apply, bu süreç kapanınca hazırlanan sürümü yerine koyacak betiği başlatır.
// Ardından uygulama kendini kapatmalıdır.
func Apply(app, tag string) error {
	dir := stagingDir(app)
	staged := filepath.Join(dir, "yeni", stagedName)
	if _, err := os.Stat(staged); err != nil {
		return errors.New("hazırlanmış güncelleme yok")
	}
	tries := strconv.Itoa(int(confirmWait / (500 * time.Millisecond)))
	cmd := exec.Command("/bin/sh", "-c", swapScript, "levi-dpi-guncelle",
		strconv.Itoa(os.Getpid()), app, staged, dir, failedFile(), tries, tag)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Relaunch, bu süreç kapanınca app'i açar. Uygulama başka bir yere
// taşındığında kullanılır; ardından uygulama kendini kapatmalıdır.
func Relaunch(app string) error {
	cmd := exec.Command("/bin/sh", "-c",
		`while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; open "$2"`,
		"levi-dpi-yeniden-ac", strconv.Itoa(os.Getpid()), app)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Confirm, güncellenen uygulamanın açıldığını betiğe bildirir. Güncelleme
// yoksa bir şey yapmaz.
func Confirm(app string) {
	dir := stagingDir(app)
	if _, err := os.Stat(dir); err == nil {
		os.WriteFile(filepath.Join(dir, "acildi"), nil, 0o644)
	}
}

// Failed, son güncelleme geri alındıysa denenen sürümün etiketini döner ve
// notu siler.
func Failed() string {
	p := failedFile()
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	os.Remove(p)
	return strings.TrimSpace(string(b))
}
