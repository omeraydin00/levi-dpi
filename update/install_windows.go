package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows'ta güncellemeyi kurulum programı yapar: Prepare onu indirip
// doğrular, Install sessizce çalıştırır. Kurulum programı açık levi-dpi'nin
// kapanmasını ister, dosyaları değiştirir ve programı yeniden açar
// (packaging/windows/levi-dpi.iss, /GUNCELLEME).

const stagingName = "guncelleme"

// CleanStaging, önceki güncellemeden kalan kurulum dosyasını siler.
func CleanStaging(dir string) { os.RemoveAll(filepath.Join(dir, stagingName)) }

// Prepare, current'tan yeni bir sürüm varsa kurulum programını dir'in altına
// indirir, doğrular ve yolunu döner. Dosya yönetici yetkisiyle
// çalıştırılacağı için dir'e yalnızca yönetici yazabilmelidir; yoksa başka
// bir program onu doğrulamadan sonra değiştirebilir.
func Prepare(ctx context.Context, dir, current string) (setup string, err error) {
	rel, err := LatestRelease(ctx)
	if err != nil {
		return "", err
	}
	if !Newer(rel.Tag, current) {
		return "", errors.New("zaten son sürüm")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	data, err := downloadSigned(ctx, rel.Assets[winAsset], rel.Assets[winAsset+".sig"])
	if err != nil {
		return "", err
	}
	CleanStaging(dir)
	defer func() {
		if err != nil {
			CleanStaging(dir)
		}
	}()
	setup = filepath.Join(dir, stagingName, winAsset)
	if err := os.Mkdir(filepath.Dir(setup), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(setup, data, 0o644); err != nil {
		return "", err
	}
	// İmza dosyanın bizden çıktığını söyler, hangi sürüm olduğunu söylemez:
	// eski ve açığı bilinen bir kurulum yeni diye sunulabilirdi.
	v, err := fileVersion(setup)
	if err != nil {
		return "", err
	}
	if v != strings.TrimPrefix(rel.Tag, "v") {
		return "", fmt.Errorf("indirilen sürüm beklenen değil: %s", v)
	}
	return setup, nil
}

// Install, hazırlanan kurulum programını çalıştırır ve bitmesini bekler. Her
// şey yolundaysa bu süreç beklerken kapanır; dönerse güncelleme olmamıştır.
func Install(setup string) error {
	err := exec.Command(setup, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/GUNCELLEME=1").Run()
	if err == nil {
		err = errors.New("kurulum bitti ama program kapanmadı")
	}
	return err
}

// fileVersion, bir exe'nin sürüm bilgisini "1.2.3" biçiminde okur.
func fileVersion(path string) (string, error) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil {
		return "", fmt.Errorf("sürüm bilgisi okunamadı: %w", err)
	}
	buf := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&buf[0])); err != nil {
		return "", fmt.Errorf("sürüm bilgisi okunamadı: %w", err)
	}
	var info *windows.VS_FIXEDFILEINFO
	var n uint32
	if err := windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\`, unsafe.Pointer(&info), &n); err != nil {
		return "", fmt.Errorf("sürüm bilgisi okunamadı: %w", err)
	}
	return fmt.Sprintf("%d.%d.%d", info.FileVersionMS>>16, info.FileVersionMS&0xffff, info.FileVersionLS>>16), nil
}
