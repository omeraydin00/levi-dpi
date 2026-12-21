// Package mobile, Android ve iOS uygulamalarının çağırdığı arayüzdür.
// gomobile bind ile Kotlin ve Swift'e açılır.
package mobile

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"levi-dpi/core"
	"levi-dpi/tunnel"
	"levi-dpi/update"
)

// Logger, olay satırlarını uygulamaya iletir.
type Logger interface {
	Log(line string)
}

var (
	mu     sync.Mutex
	tun    *tunnel.Tunnel
	engine *core.Engine
)

// Start, VPN arayüzünün dosya tanıtıcısı üzerinde tüneli başlatır.
// headerLen, her paketin başındaki ek başlığın uzunluğudur: Android'de 0,
// iOS'ta 4. Tanıtıcının sahipliği buraya geçer; Stop onu kapatır.
func Start(fd int, mtu int, headerLen int, logger Logger) error {
	mu.Lock()
	defer mu.Unlock()
	if tun != nil {
		return errors.New("zaten çalışıyor")
	}
	// Uzantılar için ayrılan bellek dardır (iOS'ta 50 MB).
	debug.SetGCPercent(50)
	if headerLen > 0 {
		debug.SetMemoryLimit(36 << 20)
	}
	logf := func(format string, args ...any) {}
	if logger != nil {
		logf = func(format string, args ...any) {
			logger.Log(fmt.Sprintf(format, args...))
		}
	}
	e, err := core.NewEngine(core.Options{Logf: logf})
	if err != nil {
		return err
	}
	t, err := tunnel.Open(fd, mtu, headerLen, e)
	if err != nil {
		return err
	}
	engine, tun = e, t
	return nil
}

// Stop, tüneli kapatır.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if tun != nil {
		tun.Close()
	}
	tun, engine = nil, nil
}

// Running, tünelin açık olup olmadığını söyler.
func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return tun != nil
}

// Opened, bu oturumda açılan engelli siteleri satır satır döner.
func Opened() string {
	mu.Lock()
	e := engine
	mu.Unlock()
	if e == nil {
		return ""
	}
	sites := make([]string, 0)
	for site := range e.Learned() {
		sites = append(sites, site)
	}
	sort.Strings(sites)
	return strings.Join(sites, "\n")
}

// Test, bir siteye karşı bütün yöntemleri dener ve sonucu metin olarak
// döner. Tünel kapalıyken çağrılmalıdır; açıkken bağlantılar zaten
// tünelden geçer.
func Test(host string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	results, err := core.Probe(ctx, core.NewResolver(nil), host, core.Strategies)
	if err != nil {
		return "çözülemedi: " + err.Error()
	}
	var sb strings.Builder
	for _, r := range results {
		mark := "✗"
		if r.OK {
			mark = "✓"
		}
		fmt.Fprintf(&sb, "%s %s (%d ms)\n", mark, r.Desc, r.Took.Milliseconds())
	}
	return sb.String()
}

// NewVersion, GitHub'da current'tan daha yeni bir sürüm varsa onun
// etiketini (ör. "v0.2.5"), yoksa ya da sorulamadıysa boş dizgi döner.
// Ağa çıktığı için ana iş parçacığında çağrılmamalıdır.
func NewVersion(current string) string {
	tag, err := update.Check(context.Background(), current)
	if err != nil {
		return ""
	}
	return tag
}
