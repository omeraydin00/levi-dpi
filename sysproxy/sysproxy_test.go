package sysproxy

import (
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func TestRecoverWith(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	cases := []struct {
		name          string
		active, alive func() bool
		disableErr    error
		want, called  bool
	}{
		{"ayar yok", no, no, nil, false, false},
		{"proxy çalışıyor", yes, yes, nil, false, false},
		{"proxy çökmüş", yes, no, nil, true, true},
		{"geri alma başarısız", yes, no, errors.New("x"), false, true},
	}
	for _, c := range cases {
		called := false
		got, err := recoverWith(c.active, c.alive, func() error { called = true; return c.disableErr })
		if got != c.want || called != c.called || (err != nil) != (c.disableErr != nil) {
			t.Errorf("%s: sonuç=%v çağrıldı=%v hata=%v", c.name, got, called, err)
		}
	}
}

func TestReenableWith(t *testing.T) {
	cases := []struct {
		name         string
		active       bool
		enableErr    error
		want, called bool
	}{
		{"kayıt yerinde", true, nil, false, false},
		{"kayıt silinmiş", false, nil, true, true},
		{"yeniden yapılamadı", false, errors.New("x"), false, true},
	}
	for _, c := range cases {
		called := false
		got, err := reenableWith(func() bool { return c.active }, func() error { called = true; return c.enableErr })
		if got != c.want || called != c.called || (err != nil) != (c.enableErr != nil) {
			t.Errorf("%s: sonuç=%v çağrıldı=%v hata=%v", c.name, got, called, err)
		}
	}
}

// İki süreç aynı anda ayara dokunamamalı: ikinci kilit, birincisi
// bırakılana kadar beklemeli.
func TestLockExclusive(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	unlock := lock()
	var mu sync.Mutex
	got := false
	done := make(chan struct{})
	go func() {
		u := lock()
		mu.Lock()
		got = true
		mu.Unlock()
		u()
		close(done)
	}()
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	early := got
	mu.Unlock()
	if early {
		t.Fatal("ikinci kilit, birincisi bırakılmadan alındı")
	}
	unlock()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("kilit bırakıldıktan sonra alınamadı")
	}
}

func TestExtendWith(t *testing.T) {
	prev := saved{"Wi-Fi": {URL: "eski"}}
	applied := map[string]bool{}
	read := func(svc string) (entry, error) {
		if svc == "Bozuk" {
			return entry{}, errors.New("okunamadı")
		}
		return entry{URL: "once-" + svc}, nil
	}
	apply := func(svc string) error {
		applied[svc] = true
		if svc == "Yarım" {
			return errors.New("yazılamadı")
		}
		return nil
	}
	added, err := extendWith(prev, []string{"Wi-Fi", "iPhone USB", "Bozuk", "Yarım"}, read, apply)
	if len(added) != 1 || added[0] != "iPhone USB" {
		t.Fatalf("eklenen: %v", added)
	}
	if err == nil {
		t.Fatal("yarım kalan servisin hatası dönmedi")
	}
	if applied["Wi-Fi"] || applied["Bozuk"] {
		t.Fatalf("dokunulmaması gereken servise yazıldı: %v", applied)
	}
	if prev["Wi-Fi"].URL != "eski" {
		t.Fatal("var olan kaydın eski ayarı değişti")
	}
	if prev["iPhone USB"].URL != "once-iPhone USB" || prev["Yarım"].URL != "once-Yarım" {
		t.Fatalf("yeni servislerin eski ayarı kaydedilmedi: %v", prev)
	}
	if _, ok := prev["Bozuk"]; ok {
		t.Fatal("okunamayan servis kayda girdi")
	}
}

func TestSanitize(t *testing.T) {
	dead := func(host, port string) bool { return host == "127.0.0.1" && port != "8080" }
	e := sanitize(entry{
		URL: "http://127.0.0.1:5555/eski.pac", Enabled: true,
		Web:    &hostPort{Enabled: true, Server: "127.0.0.1", Port: "1080"},
		Secure: &hostPort{Enabled: true, Server: "127.0.0.1", Port: "8080"},
	}, dead)
	if e.Enabled {
		t.Error("ölü PAC adresi açık kaldı")
	}
	if e.Web.Enabled {
		t.Error("ölü HTTP proxy açık kaldı")
	}
	if !e.Secure.Enabled {
		t.Error("çalışan HTTPS proxy kapatıldı")
	}
	// Kapalı ve uzak ayarlara dokunulmaz.
	e = sanitize(entry{URL: "http://proxy.sirket.local/p.pac", Enabled: true}, dead)
	if !e.Enabled {
		t.Error("uzak PAC kapatıldı")
	}
}

func TestDeadChecker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, live, _ := net.SplitHostPort(ln.Addr().String())
	dead := deadChecker("http://127.0.0.1:1923/proxy.pac")
	if dead("127.0.0.1", live) {
		t.Error("çalışan yerel proxy ölü sayıldı")
	}
	if !dead("127.0.0.1", "1923") {
		t.Error("levi-dpi'nin kendi adresi ölü sayılmadı")
	}
	if dead("10.0.0.5", "3128") {
		t.Error("uzak proxy ölü sayıldı")
	}
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	_, gone, _ := net.SplitHostPort(ln2.Addr().String())
	ln2.Close()
	if !dead("localhost", gone) {
		t.Error("kapalı yerel port ölü sayılmadı")
	}
}

func TestMatches(t *testing.T) {
	pac := "http://127.0.0.1:1923/proxy.pac"
	ours := func() *hostPort { return &hostPort{Enabled: true, Server: "127.0.0.1", Port: "1923"} }
	ok := entry{URL: pac, Enabled: true, Web: ours(), Secure: ours()}
	if !matches(ok, pac) {
		t.Error("doğru ayar uyuşmadı")
	}
	bad := entry{URL: pac, Enabled: true, Web: ours(), Secure: &hostPort{Enabled: false, Server: "127.0.0.1", Port: "1923"}}
	if matches(bad, pac) {
		t.Error("kapatılmış HTTPS proxy uyuştu")
	}
	if !matches(entry{URL: pac, Enabled: true}, pac) {
		t.Error("Windows biçimi uyuşmadı")
	}
}
