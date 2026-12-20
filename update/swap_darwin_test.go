package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Test ikilisi LEVI_DPI_TEST_ASILI ile çalıştırılırsa açılıp onay vermeyen
// (asılı kalan) bir sürüm gibi davranır.
func TestMain(m *testing.M) {
	if os.Getenv("LEVI_DPI_TEST_ASILI") != "" {
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// swapEnv, betiğin çalıştırdığı open'ı bir sahtesiyle değiştirir: çağrıları
// kaydeder, --guncellendi ile açılan sürümü başlatır ve onaylasın istenirse
// onay dosyasını yazar.
func swapEnv(t *testing.T, confirm bool) (root, app, dir, openLog string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "Masaüstü İndirilenler (1)")
	app = filepath.Join(root, "levi-dpi 2.app")
	dir = stagingDir(app)
	newApp := filepath.Join(dir, "yeni", stagedName)
	for _, a := range []string{app, newApp} {
		if err := os.MkdirAll(filepath.Join(a, "Contents", "MacOS"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(app, "Contents", "eski"), nil, 0o644)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(newApp, "Contents", "MacOS", "levi-dpi"), b, 0o755)

	bin := t.TempDir()
	openLog = filepath.Join(bin, "open.log")
	onay := ""
	if confirm {
		onay = `touch "$(dirname "$1")/` + stagingName + `/acildi"`
	}
	fake := `#!/bin/sh
echo "$*" >> "` + openLog + `"
if [ "$2" = "--args" ]; then
	# macOS uygulamayı yolun ayrıştırılmış Unicode biçimiyle başlatır.
	p=$(printf '%s' "$1" | iconv -f UTF-8 -t UTF-8-MAC)
	LEVI_DPI_TEST_ASILI=1 nohup "$p/Contents/MacOS/levi-dpi" >/dev/null 2>&1 &
	echo $! > "` + filepath.Join(bin, "pid") + `"
	` + onay + `
fi
`
	os.WriteFile(filepath.Join(bin, "open"), []byte(fake), 0o755)
	t.Setenv("PATH", bin+":/usr/bin:/bin:/usr/sbin:/sbin")
	return
}

func runSwap(t *testing.T, app, dir, fail string) {
	t.Helper()
	gone := exec.Command("/usr/bin/true")
	gone.Run()
	cmd := exec.Command("/bin/sh", "-c", swapScript, "levi-dpi-guncelle",
		strconv.Itoa(gone.Process.Pid), app, filepath.Join(dir, "yeni", stagedName),
		dir, fail, "6", "v9.9.9")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("betik: %v: %s", err, out)
	}
}

func startedPid(t *testing.T, openLog string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(filepath.Dir(openLog), "pid"))
	if err != nil {
		t.Fatal("yeni sürüm açılmadı")
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}

func TestSwapConfirmed(t *testing.T) {
	_, app, dir, openLog := swapEnv(t, true)
	fail := filepath.Join(t.TempDir(), "basarisiz")
	runSwap(t, app, dir, fail)
	pid := startedPid(t, openLog)
	defer syscall.Kill(pid, syscall.SIGKILL)

	if _, err := os.Stat(filepath.Join(app, "Contents", "eski")); err == nil {
		t.Error("eski sürüm yerinde kaldı")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("hazırlık klasörü silinmedi")
	}
	if _, err := os.Stat(fail); err == nil {
		t.Error("başarısızlık notu yazıldı")
	}
	if syscall.Kill(pid, 0) != nil {
		t.Error("onay veren yeni sürüm kapatıldı")
	}
}

func TestSwapRollback(t *testing.T) {
	_, app, dir, openLog := swapEnv(t, false)
	fail := filepath.Join(t.TempDir(), "basarisiz")
	runSwap(t, app, dir, fail)
	pid := startedPid(t, openLog)
	defer syscall.Kill(pid, syscall.SIGKILL)

	if _, err := os.Stat(filepath.Join(app, "Contents", "eski")); err != nil {
		t.Error("eski sürüm geri konmadı")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("hazırlık klasörü silinmedi")
	}
	if b, _ := os.ReadFile(fail); string(b) != "v9.9.9" {
		t.Errorf("başarısızlık notu %q", b)
	}
	// Süreç betiğin çocuğu değil; ölünce init toplar. Biraz bekle.
	for i := 0; i < 20 && syscall.Kill(pid, 0) == nil; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		t.Error("onay vermeyen sürüm kapatılmadı")
	}
	log, _ := os.ReadFile(openLog)
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "--args --guncellendi") || lines[1] != app {
		t.Errorf("open çağrıları: %q", lines)
	}
}
