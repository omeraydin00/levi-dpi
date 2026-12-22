package update

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serveSetup, verilen dosyayı sürümün kurulum programı olarak sunar.
func serveSetup(t *testing.T, tag string, setup []byte, sig string) {
	t.Helper()
	serveReleases(t, map[string][]byte{"/kur": setup, "/sig": []byte(sig)}, testRelease{
		Tag: tag, Assets: map[string]string{winAsset: "/kur", winAsset + ".sig": "/sig"},
	})
}

func TestPrepareWindows(t *testing.T) {
	pub, priv := testKeys(t)
	old := publicKey
	publicKey = pub
	t.Cleanup(func() { publicKey = old })

	// Sürüm bilgisi olan, her Windows'ta bulunan bir exe. Sürümü kopyasından
	// okunur: sistem klasöründeki aslı başka bir sürüm bildirebiliyor.
	setup, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"))
	if err != nil {
		t.Skip(err)
	}
	sample := filepath.Join(t.TempDir(), winAsset)
	if err := os.WriteFile(sample, setup, 0o644); err != nil {
		t.Fatal(err)
	}
	version, err := fileVersion(sample)
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := Sign(priv, setup)
	_, otherPriv := testKeys(t)
	foreign, _ := Sign(otherPriv, setup)

	cases := []struct {
		name, tag, sig, current, wantErr string
	}{
		{"doğru güncelleme", "v" + version, sig, "0.2.9", ""},
		{"başka anahtarla imzalı", "v" + version, foreign, "0.2.9", "imzası doğrulanamadı"},
		{"etiketle sürüm farklı", "v99.0.0", sig, "0.2.9", "beklenen değil"},
		{"zaten son sürüm", "v" + version, sig, version, "son sürüm"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			serveSetup(t, c.tag, setup, c.sig)
			dir := t.TempDir()
			path, err := Prepare(context.Background(), dir, c.current)
			if c.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				if b, err := os.ReadFile(path); err != nil || len(b) != len(setup) {
					t.Fatalf("kurulum dosyası yazılmadı: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("beklenen hata %q, gelen %v", c.wantErr, err)
			}
			if _, err := os.Stat(filepath.Join(dir, stagingName)); !os.IsNotExist(err) {
				t.Fatal("başarısız denemeden sonra dosya kaldı")
			}
		})
	}
}
