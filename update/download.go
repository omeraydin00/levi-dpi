package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// maxDownload, indirilen bir güncellemenin en büyük boyutudur.
const maxDownload = 200 << 20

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

// downloadSigned, dosyayı ve imzasını indirir; imza uygulamadaki açık
// anahtarla tutmazsa hata döner.
func downloadSigned(ctx context.Context, url, sigURL string) ([]byte, error) {
	sig, err := download(ctx, sigURL, 4096)
	if err != nil {
		return nil, err
	}
	data, err := download(ctx, url, maxDownload)
	if err != nil {
		return nil, err
	}
	if !Verify(data, string(sig)) {
		return nil, errors.New("güncellemenin imzası doğrulanamadı")
	}
	return data, nil
}
