// Package update, GitHub'da daha yeni bir levi-dpi sürümü olup olmadığına
// bakar. Mac'te ve Windows'ta uygulama yeni sürümü kullanıcı isteyince
// indirip kurabilir (install_darwin.go, install_windows.go); indirilen dosya
// sürümü yayınlayanın anahtarıyla imzalı değilse kurulmaz.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	api = "https://api.github.com/repos/omeraydin00/levi-dpi/releases?per_page=20"

	macAsset     = "levi-dpi-mac.zip"
	winAsset     = "levi-dpi-kur.exe"
	androidAsset = "levi-dpi.apk"
)

// wanted, bir sürümün bu cihaza önerilmesi için içinde olması gereken
// dosyalardır. Yalnızca bir cihaz için çıkan sürüm diğerlerine gösterilmez.
// Windows'ta imza da aranır: dosya yüklenip imzası Mac'te sonradan eklenir.
func wanted(goos string) []string {
	switch goos {
	case "darwin":
		return []string{macAsset}
	case "windows":
		return []string{winAsset, winAsset + ".sig"}
	case "android":
		return []string{androidAsset}
	}
	return nil
}

// Page, bir sürümün indirme sayfasıdır.
func Page(tag string) string {
	return "https://github.com/omeraydin00/levi-dpi/releases/tag/" + tag
}

// apiURL, sürüm listesinin adresidir. Denemelerde
// LEVI_DPI_GUNCELLEME_API ile yerel bir sunucuya çevrilebilir.
func apiURL() string {
	if v := os.Getenv("LEVI_DPI_GUNCELLEME_API"); v != "" {
		return v
	}
	return api
}

// Release, bir sürümün etiketi ve dosyalarının indirme adresleridir.
type Release struct {
	Tag    string
	Assets map[string]string
}

type releaseInfo struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// LatestRelease, bu cihaz için dosyası olan en yeni sürümün bilgisini döner.
func LatestRelease(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL(), nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "levi-dpi")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("github: %s", resp.Status)
	}
	var list []releaseInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return Release{}, err
	}
	rel, ok := newest(list, wanted(runtime.GOOS))
	if !ok {
		return Release{}, errors.New("github: bu cihaz için sürüm yok")
	}
	return rel, nil
}

// newest, istenen dosyaların hepsi olan en yeni sürümü seçer.
func newest(list []releaseInfo, want []string) (best Release, ok bool) {
next:
	for _, r := range list {
		if _, valid := parse(r.Tag); !valid || r.Draft || r.Prerelease {
			continue
		}
		assets := map[string]string{}
		for _, a := range r.Assets {
			assets[a.Name] = a.URL
		}
		for _, name := range want {
			if assets[name] == "" {
				continue next
			}
		}
		if !ok || Newer(r.Tag, best.Tag) {
			best, ok = Release{Tag: r.Tag, Assets: assets}, true
		}
	}
	return best, ok
}

// Latest, son sürümün etiketini (ör. "v0.2.2") döner.
func Latest(ctx context.Context) (string, error) {
	r, err := LatestRelease(ctx)
	return r.Tag, err
}

// Check, current'tan daha yeni bir sürüm varsa onun etiketini, yoksa boş
// dizgi döner.
func Check(ctx context.Context, current string) (string, error) {
	tag, err := Latest(ctx)
	if err != nil {
		return "", err
	}
	if Newer(tag, current) {
		return tag, nil
	}
	return "", nil
}

// Newer, a sürümü b'den yeniyse true döner. "v0.2.10" ile "0.2.9" gibi
// yazımları sayı sayı karşılaştırır; okunamayan bir sürüm yeni sayılmaz.
func Newer(a, b string) bool {
	pa, ok1 := parse(a)
	pb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	// "1.2.3-beta" gibi eklerin sayısal kısmı alınır.
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
