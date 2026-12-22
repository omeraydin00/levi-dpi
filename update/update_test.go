package update

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type testRelease struct {
	Tag    string
	Assets map[string]string // dosya adı -> sunucudaki yolu
}

// serveReleases, GitHub'ın sürüm listesini ve dosyaları sunan bir sunucu
// açar; paket onu kullanır.
func serveReleases(t *testing.T, files map[string][]byte, list ...testRelease) {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/releases" {
			b, ok := files[req.URL.Path]
			if !ok {
				http.NotFound(w, req)
				return
			}
			w.Write(b)
			return
		}
		out := []map[string]any{}
		for _, r := range list {
			assets := []map[string]string{}
			for name, path := range r.Assets {
				assets = append(assets, map[string]string{"name": name, "browser_download_url": srv.URL + path})
			}
			out = append(out, map[string]any{"tag_name": r.Tag, "assets": assets})
		}
		json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("LEVI_DPI_GUNCELLEME_API", srv.URL+"/releases")
}

// Her cihaz, içinde kendi dosyası olan en yeni sürümü görür.
func TestNewestPerDevice(t *testing.T) {
	var list []releaseInfo
	err := json.Unmarshal([]byte(`[
		{"tag_name": "v0.4.0", "prerelease": true, "assets": [
			{"name": "levi-dpi-mac.zip", "browser_download_url": "x"}, {"name": "levi-dpi.apk", "browser_download_url": "x"}]},
		{"tag_name": "v0.3.2", "assets": [{"name": "levi-dpi-kur.exe", "browser_download_url": "x"}]},
		{"tag_name": "v0.3.1", "assets": [
			{"name": "levi-dpi-kur.exe", "browser_download_url": "x"}, {"name": "levi-dpi-kur.exe.sig", "browser_download_url": "x"}]},
		{"tag_name": "v0.2.9", "assets": [{"name": "levi-dpi-mac.zip", "browser_download_url": "x"}]},
		{"tag_name": "v0.3.0", "assets": [
			{"name": "levi-dpi-mac.zip", "browser_download_url": "x"}, {"name": "levi-dpi.apk", "browser_download_url": "x"}]}
	]`), &list)
	if err != nil {
		t.Fatal(err)
	}
	for goos, want := range map[string]string{"windows": "v0.3.1", "darwin": "v0.3.0", "android": "v0.3.0"} {
		if rel, ok := newest(list, wanted(goos)); !ok || rel.Tag != want {
			t.Errorf("%s: %q, beklenen %q", goos, rel.Tag, want)
		}
	}
	if _, ok := newest(list[:2], wanted("windows")); ok {
		t.Error("imzası olmayan sürüm Windows'a önerildi")
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.2.2", "0.2.1", true},
		{"v0.2.1", "0.2.1", false},
		{"v0.2.1", "0.2.2", false},
		{"v0.2.10", "0.2.9", true},
		{"v1.0", "0.9.9", true},
		{"v0.3.0-beta", "0.2.9", true},
		{"bozuk", "0.2.1", false},
		{"v0.2.2", "", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, beklenen %v", c.a, c.b, got, c.want)
		}
	}
}
