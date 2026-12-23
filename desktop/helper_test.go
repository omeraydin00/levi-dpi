//go:build !windows

package desktop

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"levi-dpi/sysproxy"
)

// fakeSystem, yardımcının yaptığı ayarı bellekte tutar.
type fakeSystem struct {
	mu  sync.Mutex
	pac string
	err error
}

func (f *fakeSystem) get() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pac
}

func (f *fakeSystem) set(pac string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.pac = pac
	return nil
}

func startHelper(t *testing.T, sock string, f *fakeSystem) net.Listener {
	t.Helper()
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	h := &helperServer{
		enable:  f.set,
		disable: func() error { return f.set("") },
		keep:    func(_ string, done <-chan struct{}) { <-done },
	}
	go h.serve(l)
	t.Cleanup(func() { l.Close() })
	return l
}

// Soket yolu en çok 104 karakter olabildiği için t.TempDir kullanılmaz.
func helperSocket(t *testing.T) string {
	dir, err := os.MkdirTemp("/tmp", "levi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestHelperSession(t *testing.T) {
	sock, f := helperSocket(t), &fakeSystem{}
	startHelper(t, sock, f)
	c, err := connectHelper(sock, 1923, "/Applications/levi dpi.app", 10*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.get(); got != "http://127.0.0.1:1923/proxy.pac" {
		t.Fatalf("ayar = %q", got)
	}
	if _, err := connectHelper(sock, 1924, "", time.Millisecond, nil); err == nil || errors.Is(err, sysproxy.ErrNeedsAdmin) {
		t.Fatalf("ikinci oturum reddedilmeliydi: %v", err)
	}
	if err := c.close(); err != nil {
		t.Fatal(err)
	}
	if got := f.get(); got != "" {
		t.Fatalf("kapanınca ayar kaldı: %q", got)
	}
}

// Uygulama çökerse bağlantı kopar, ayar geri alınır.
func TestHelperCrash(t *testing.T) {
	sock, f := helperSocket(t), &fakeSystem{}
	startHelper(t, sock, f)
	c, _, err := openHelper(sock, 1923, "")
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	eventually(t, "ayar geri alınmadı", func() bool { return f.get() == "" })
}

// Yardımcı yeniden başlarsa uygulama kendisi bağlanıp ayarı baştan yaptırır.
func TestHelperReconnect(t *testing.T) {
	sock := helperSocket(t)
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	first := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		c.Write([]byte(helperHello + "\n"))
		c.Read(make([]byte, 256))
		c.Write([]byte("tamam\n"))
		first <- c
	}()
	c, err := connectHelper(sock, 1923, "", 10*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	(<-first).Close()
	f := &fakeSystem{}
	startHelper(t, sock, f)
	eventually(t, "yeniden bağlanmadı", func() bool { return f.get() != "" })
	if err := c.close(); err != nil {
		t.Fatal(err)
	}
	if f.get() != "" {
		t.Fatal("kapanınca ayar kaldı")
	}
}

func TestHelperErrors(t *testing.T) {
	sock := helperSocket(t)
	if _, err := connectHelper(sock, 1923, "", time.Millisecond, nil); !errors.Is(err, sysproxy.ErrNeedsAdmin) {
		t.Fatalf("kurulu değilken: %v", err)
	}
	f := &fakeSystem{err: errors.New("olmadı")}
	startHelper(t, sock, f)
	if _, err := connectHelper(sock, 1923, "", time.Millisecond, nil); err == nil || err.Error() != "olmadı" {
		t.Fatalf("hata iletilmedi: %v", err)
	}
	// Hatadan sonra yeni oturum açılabilmeli.
	f.mu.Lock()
	f.err = nil
	f.mu.Unlock()
	eventually(t, "oturum yeri boşalmadı", func() bool {
		c, err := connectHelper(sock, 1923, "", time.Millisecond, nil)
		return err == nil && c.close() == nil
	})
}

func TestHelperOldVersion(t *testing.T) {
	sock := helperSocket(t)
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err == nil {
			c.Write([]byte("levi-dpi-yardimci 0\n"))
			c.Read(make([]byte, 1))
			c.Close()
		}
	}()
	if _, err := connectHelper(sock, 1923, "", time.Millisecond, nil); !errors.Is(err, sysproxy.ErrNeedsAdmin) {
		t.Fatalf("eski sürümde yeniden izin istenmeli: %v", err)
	}
}

func TestParseOpen(t *testing.T) {
	if p, app, err := parseOpen("ac 1923 /Uygulamalar/levi dpi.app\n"); err != nil || p != 1923 || app != "/Uygulamalar/levi dpi.app" {
		t.Fatal(p, app, err)
	}
	for _, bad := range []string{"", "ac", "ac x", "ac 80", "ac 70000", "kapat 1923", "ac 1923@kotu.com"} {
		if _, _, err := parseOpen(bad); err == nil {
			t.Errorf("%q kabul edildi", bad)
		}
	}
}

func TestWatchApp(t *testing.T) {
	dir := t.TempDir()
	app, file := filepath.Join(dir, "a.app"), filepath.Join(dir, "yol")
	os.Mkdir(app, 0o755)
	os.WriteFile(file, []byte(app), 0o644)
	removed := make(chan struct{})
	h := &helperServer{}
	go h.watchApp(file, 5*time.Millisecond, func() { close(removed) })
	select {
	case <-removed:
		t.Fatal("uygulama yerindeyken kaldırıldı")
	case <-time.After(60 * time.Millisecond):
	}
	os.Remove(app)
	select {
	case <-removed:
	case <-time.After(2 * time.Second):
		t.Fatal("uygulama silinince kaldırılmadı")
	}
}
