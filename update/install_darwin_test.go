package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeApp, verilen kimlik ve sürümle küçük bir uygulama paketi yapar ve
// zip'ini döner.
func fakeApp(t *testing.T, id, version string) []byte {
	t.Helper()
	dir := t.TempDir()
	app := filepath.Join(dir, "levi-dpi.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>` + id + `</string>
<key>CFBundleShortVersionString</key><string>` + version + `</string>
</dict></plist>`
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644)
	os.WriteFile(filepath.Join(app, "Contents", "MacOS", "levi-dpi"), []byte("#!/bin/sh\n"), 0o755)
	zip := filepath.Join(dir, "a.zip")
	if out, err := exec.Command("/usr/bin/ditto", "-c", "-k", "--keepParent", app, zip).CombinedOutput(); err != nil {
		t.Fatalf("ditto: %v %s", err, out)
	}
	b, err := os.ReadFile(zip)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type fakeRelease struct {
	tag      string
	zip      []byte
	sig      string
	noSigURL bool
}

func serve(t *testing.T, r fakeRelease) {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/latest":
			assets := []map[string]string{{"name": macAsset, "browser_download_url": srv.URL + "/zip"}}
			if !r.noSigURL {
				assets = append(assets, map[string]string{"name": macAsset + ".sig", "browser_download_url": srv.URL + "/sig"})
			}
			json.NewEncoder(w).Encode(map[string]any{"tag_name": r.tag, "assets": assets})
		case "/zip":
			w.Write(r.zip)
		case "/sig":
			w.Write([]byte(r.sig))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("LEVI_DPI_GUNCELLEME_API", srv.URL+"/latest")
}

func TestPrepare(t *testing.T) {
	pub, priv := testKeys(t)
	old := publicKey
	publicKey = pub
	t.Cleanup(func() { publicKey = old })

	good := fakeApp(t, bundleID, "0.2.3")
	goodSig, _ := Sign(priv, good)
	_, otherPriv := testKeys(t)
	foreignSig, _ := Sign(otherPriv, good)
	wrongID := fakeApp(t, "baska.uygulama", "0.2.3")
	wrongIDSig, _ := Sign(priv, wrongID)
	wrongVer := fakeApp(t, bundleID, "0.2.9")
	wrongVerSig, _ := Sign(priv, wrongVer)

	cases := []struct {
		name    string
		rel     fakeRelease
		current string
		wantErr string
	}{
		{"doğru güncelleme", fakeRelease{tag: "v0.2.3", zip: good, sig: goodSig}, "0.2.2", ""},
		{"başka anahtarla imzalı", fakeRelease{tag: "v0.2.3", zip: good, sig: foreignSig}, "0.2.2", "imzası doğrulanamadı"},
		{"imza dosyası yok", fakeRelease{tag: "v0.2.3", zip: good, noSigURL: true}, "0.2.2", "uygulama içinden kurulamıyor"},
		{"başka uygulama", fakeRelease{tag: "v0.2.3", zip: wrongID, sig: wrongIDSig}, "0.2.2", "levi-dpi bulunamadı"},
		{"etiketle sürüm farklı", fakeRelease{tag: "v0.2.3", zip: wrongVer, sig: wrongVerSig}, "0.2.2", "beklenen değil"},
		{"zaten son sürüm", fakeRelease{tag: "v0.2.2", zip: good, sig: goodSig}, "0.2.2", "son sürüm"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			serve(t, c.rel)
			// Kullanıcının uygulamasının adı ve yolu farklı olabilir.
			app := filepath.Join(t.TempDir(), "Uygulama Klasörü (1)", "levi-dpi 2.app")
			os.MkdirAll(app, 0o755)
			tag, err := Prepare(context.Background(), app, c.current)
			staged := filepath.Join(stagingDir(app), "yeni", stagedName)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("hata: %v", err)
				}
				if tag != c.rel.tag {
					t.Fatalf("etiket %q", tag)
				}
				if plistValue(staged, "CFBundleShortVersionString") != "0.2.3" {
					t.Fatal("hazırlanan sürüm yok")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("beklenen hata %q, gelen %v", c.wantErr, err)
			}
			if _, err := os.Stat(stagingDir(app)); !os.IsNotExist(err) {
				t.Fatal("başarısız denemeden sonra hazırlık klasörü kaldı")
			}
		})
	}
}

func TestPrepareNoPermission(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "levi-dpi.app")
	os.MkdirAll(app, 0o755)
	os.Chmod(app, 0o555)
	defer os.Chmod(app, 0o755)
	if _, err := Prepare(context.Background(), app, "0.2.2"); err != ErrNoPermission {
		t.Fatalf("yazılamayan uygulama için %v", err)
	}
	os.Chmod(app, 0o755)
	os.Chmod(root, 0o555)
	defer os.Chmod(root, 0o755)
	if _, err := Prepare(context.Background(), app, "0.2.2"); err != ErrNoPermission {
		t.Fatalf("yazılamayan klasör için %v", err)
	}
}

func TestPrepareTranslocated(t *testing.T) {
	if _, err := Prepare(context.Background(), "/private/var/folders/x/AppTranslocation/y/d/levi-dpi.app", "0.2.2"); err != ErrNotWritable {
		t.Fatalf("taşınmamış uygulama için %v", err)
	}
}
