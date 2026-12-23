//go:build !windows

package desktop

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"levi-dpi/sysproxy"
)

// Yardımcı: ağ ayarını değiştirmek için yönetici izni isteyen Mac'lerde
// (parola istenmesi seçilmişse ya da kullanıcı yönetici değilse) ayarı
// uygulamanın yerine yapan, root olarak çalışan küçük program. Kullanıcı
// panelden bir kez izin verince kurulur; izin gerekmeyen Mac'lerde hiç
// kurulmaz.
//
// Uygulama bir soketle bağlanıp yalnızca proxy'nin portunu söyler. Ayar
// bağlantı açık kaldığı sürece durur; uygulama kapanınca ya da çökünce
// bağlantı kopar ve yardımcı eski ayarı geri yükler. Yazılacak adres hep
// 127.0.0.1'dir ve eski ayarı yardımcı kendisi okuyup saklar: bağlanan
// program başka bir proxy yazdıramaz.
//
// Konuşma satır satırdır:
//
//	yardımcı:  levi-dpi-yardimci 1
//	uygulama:  ac 1923 /Applications/levi-dpi.app
//	yardımcı:  tamam   (ya da "hata <neden>")
const helperHello = "levi-dpi-yardimci 1"

// helperServer, yardımcının bağlantılara bakan tarafıdır. Ayarı yapan
// fonksiyonlar denemelerde değiştirilebilsin diye alandadır.
type helperServer struct {
	enable  func(pacURL string) error
	disable func() error
	keep    func(pacURL string, done <-chan struct{})
	setApp  func(app string)

	mu   sync.Mutex
	busy bool
}

func (h *helperServer) serve(l net.Listener) error {
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go h.handle(c)
	}
}

// acquire, aynı anda tek oturum olmasını sağlar.
func (h *helperServer) acquire() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.busy {
		return false
	}
	h.busy = true
	return true
}

func (h *helperServer) release() {
	h.mu.Lock()
	h.busy = false
	h.mu.Unlock()
}

func parseOpen(line string) (port int, app string, err error) {
	parts := strings.SplitN(strings.TrimSpace(line), " ", 3)
	if len(parts) < 2 || parts[0] != "ac" {
		return 0, "", errors.New("anlaşılmayan istek")
	}
	port, err = strconv.Atoi(parts[1])
	if err != nil || port < 1024 || port > 65535 {
		return 0, "", errors.New("geçersiz port")
	}
	if len(parts) == 3 {
		app = parts[2]
	}
	return port, app, nil
}

func (h *helperServer) handle(c net.Conn) {
	defer c.Close()
	fmt.Fprintln(c, helperHello)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReaderSize(c, 4096)
	line, err := r.ReadSlice('\n')
	if err != nil {
		return
	}
	port, app, err := parseOpen(string(line))
	if err != nil {
		fmt.Fprintln(c, "hata", err)
		return
	}
	if !h.acquire() {
		fmt.Fprintln(c, "hata başka bir levi-dpi açık")
		return
	}
	defer h.release()
	pac := fmt.Sprintf("http://127.0.0.1:%d/proxy.pac", port)
	if err := h.enable(pac); err != nil {
		fmt.Fprintln(c, "hata", strings.ReplaceAll(err.Error(), "\n", " "))
		return
	}
	if app != "" && h.setApp != nil {
		h.setApp(app)
	}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		h.keep(pac, done)
	}()
	fmt.Fprintln(c, "tamam")
	// Uygulama bağlantıyı kapatana ya da sonlanana kadar bekle.
	c.SetReadDeadline(time.Time{})
	for {
		if _, err := r.ReadByte(); err != nil {
			break
		}
	}
	close(done)
	<-stopped
	if err := h.disable(); err != nil {
		fmt.Fprintln(c, "hata", strings.ReplaceAll(err.Error(), "\n", " "))
	}
}

// helperConn, uygulamanın yardımcıya açık bağlantısıdır.
type helperConn struct {
	mu     sync.Mutex
	conn   *net.UnixConn
	closed bool
	gone   chan struct{} // izleme bitince kapanır
	last   string        // yardımcının kapanırken yazdığı hata
}

// openHelper, yardımcıya bağlanıp ayarı yaptırır. Yardımcı kurulu değilse ya
// da sürümü eskiyse ErrNeedsAdmin döner; o zaman yeniden izin istenir.
func openHelper(sock string, port int, app string) (*net.UnixConn, *bufio.Reader, error) {
	nc, err := net.DialTimeout("unix", sock, 3*time.Second)
	if err != nil {
		return nil, nil, sysproxy.ErrNeedsAdmin
	}
	c := nc.(*net.UnixConn)
	c.SetDeadline(time.Now().Add(30 * time.Second))
	r := bufio.NewReader(c)
	hello, err := r.ReadString('\n')
	if err != nil || strings.TrimSpace(hello) != helperHello {
		c.Close()
		return nil, nil, sysproxy.ErrNeedsAdmin
	}
	fmt.Fprintf(c, "ac %d %s\n", port, app)
	reply, err := r.ReadString('\n')
	if err != nil {
		c.Close()
		return nil, nil, fmt.Errorf("yardımcı cevap vermedi: %w", err)
	}
	if reply = strings.TrimSpace(reply); reply != "tamam" {
		c.Close()
		return nil, nil, errors.New(strings.TrimPrefix(reply, "hata "))
	}
	c.SetDeadline(time.Time{})
	return c, r, nil
}

// connectHelper, bağlantıyı açar ve izler: yardımcı yeniden başlarsa ayar
// geri alınmış olur, o yüzden yeniden bağlanıp baştan yaptırır.
func connectHelper(sock string, port int, app string, retry time.Duration, logf func(string, ...any)) (*helperConn, error) {
	c, r, err := openHelper(sock, port, app)
	if err != nil {
		return nil, err
	}
	h := &helperConn{conn: c, gone: make(chan struct{})}
	go func() {
		defer close(h.gone)
		for {
			for {
				line, err := r.ReadString('\n')
				if msg := strings.TrimSpace(line); msg != "" {
					h.mu.Lock()
					h.last = strings.TrimPrefix(msg, "hata ")
					h.mu.Unlock()
				}
				if err != nil {
					break
				}
			}
			c.Close()
			for {
				h.mu.Lock()
				closed := h.closed
				h.mu.Unlock()
				if closed {
					return
				}
				time.Sleep(retry)
				if c, r, err = openHelper(sock, port, app); err == nil {
					break
				}
			}
			h.mu.Lock()
			h.conn, h.last = c, ""
			if h.closed {
				c.CloseWrite()
			}
			h.mu.Unlock()
			if logf != nil {
				logf("yardımcıya yeniden bağlanıldı")
			}
		}
	}()
	return h, nil
}

// close, bağlantıyı kapatır ve yardımcının eski ayarı geri yüklemesini
// bekler.
func (h *helperConn) close() error {
	h.mu.Lock()
	h.closed = true
	h.conn.CloseWrite()
	h.mu.Unlock()
	select {
	case <-h.gone:
	case <-time.After(20 * time.Second):
		return errors.New("yardımcı ayarı geri almadı")
	}
	if h.last != "" {
		return errors.New(h.last)
	}
	return nil
}
