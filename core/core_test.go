package core

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// captureHello, crypto/tls'in host için ürettiği ClientHello'yu yakalar.
func captureHello(t *testing.T, host string) []byte {
	t.Helper()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go tls.Client(a, &tls.Config{ServerName: host}).Handshake()
	b.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := b.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if need := tlsRecordNeed(buf); need > 0 && len(buf) >= need {
			return buf
		}
		if err != nil {
			t.Fatalf("ClientHello okunamadı: %v", err)
		}
	}
}

func TestParseClientHello(t *testing.T) {
	for _, host := range []string{"discord.com", "a.io", "cok-uzun-bir-alt-alan.ornek.com.tr"} {
		hello := captureHello(t, host)
		info, ok := parseClientHello(hello)
		if !ok {
			t.Fatalf("%s: çözülemedi", host)
		}
		if got := sniName(hello, info); got != host {
			t.Errorf("SNI = %q, beklenen %q", got, host)
		}
	}
	if _, ok := parseClientHello([]byte("GET / HTTP/1.1\r\n\r\n")); ok {
		t.Error("HTTP isteği ClientHello sayıldı")
	}
	hello := captureHello(t, "discord.com")
	if _, ok := parseClientHello(hello[:len(hello)-10]); ok {
		t.Error("eksik kayıt ClientHello sayıldı")
	}
}

// joinRecords, art arda gelen TLS kayıtlarının gövdelerini birleştirir.
func joinRecords(t *testing.T, b []byte) []byte {
	t.Helper()
	var body []byte
	for len(b) > 0 {
		if len(b) < tlsRecordHeader || b[0] != 0x16 {
			t.Fatalf("bozuk kayıt başlığı")
		}
		n := int(binary.BigEndian.Uint16(b[3:5]))
		if len(b) < tlsRecordHeader+n {
			t.Fatalf("kayıt kısa")
		}
		body = append(body, b[tlsRecordHeader:tlsRecordHeader+n]...)
		b = b[tlsRecordHeader+n:]
	}
	return body
}

func TestPlanKeepsContent(t *testing.T) {
	hello := captureHello(t, "discord.com")
	info, _ := parseClientHello(hello)
	orig := hello[tlsRecordHeader:]
	for _, s := range Strategies {
		buf, cuts := s.plan(hello)
		if !bytes.Equal(joinRecords(t, buf), orig) {
			t.Errorf("%s: kayıt gövdeleri özgün ClientHello'yu vermiyor", s.Name)
		}
		prev := 0
		for _, c := range cuts {
			if c <= prev || c >= len(buf) {
				t.Errorf("%s: geçersiz sınır %d", s.Name, c)
			}
			prev = c
		}
		if s.plain() {
			continue
		}
		// Yöntem uygulandıktan sonra ad, tek bir parçanın içinde
		// bütün olarak durmamalı.
		name := []byte(sniName(hello, info))
		start := 0
		for _, c := range append(cuts, len(buf)) {
			seg := buf[start:c]
			if s.Record == nil && bytes.Contains(seg, name) {
				t.Errorf("%s: ad tek parçada bütün duruyor", s.Name)
			}
			start = c
		}
		if s.Record != nil && bytes.Contains(buf, name) {
			t.Errorf("%s: ad kayıt bölünmesine rağmen bitişik", s.Name)
		}
	}
}

func TestHTTPHostCut(t *testing.T) {
	req := []byte("GET / HTTP/1.1\r\nUser-Agent: x\r\nHost: ornek.com\r\n\r\n")
	cut := httpHostCut(req)
	if cut <= 0 {
		t.Fatal("Host bulunamadı")
	}
	if bytes.Contains(req[:cut], []byte("ornek.com")) || bytes.Contains(req[cut:], []byte("ornek.com")) {
		t.Error("Host değeri bölünmedi")
	}
	if httpHostCut([]byte("GET / HTTP/1.1\r\n\r\n")) != 0 {
		t.Error("Host yokken sınır döndü")
	}
}

func TestLearnKey(t *testing.T) {
	for in, want := range map[string]string{
		"gateway.discord.gg": "discord.gg",
		"cdn.discordapp.com": "discordapp.com",
		"discord.com":        "discord.com",
		"a.b.ornek.com.tr":   "ornek.com.tr",
		"localhost":          "localhost",
	} {
		if got := learnKey(in); got != want {
			t.Errorf("learnKey(%q) = %q, beklenen %q", in, got, want)
		}
	}
}

// ---- sahte sağlayıcı + sunucu --------------------------------------------

func testCert(t *testing.T, names ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		DNSNames:              names,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

type replayConn struct {
	net.Conn
	r io.Reader
}

func (c *replayConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// censoredServer, önünde SNI'ye bakan bir cihaz varmış gibi davranan bir TLS
// sunucusu açar. İlk TLS kaydında blocked adı okunabiliyorsa bağlantıyı RST
// ile keser; cihaz, gerçek sağlayıcı gibi TCP parçalarını birleştirir ama
// TLS kayıtlarını birleştirmez.
func censoredServer(t *testing.T, cert tls.Certificate, blocked string) (addr string, resets *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	resets = new(atomic.Int32)
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				c.SetReadDeadline(time.Now().Add(3 * time.Second))
				var seen []byte
				tmp := make([]byte, 4096)
				for {
					n, err := c.Read(tmp)
					seen = append(seen, tmp[:n]...)
					if need := tlsRecordNeed(seen); need > 0 && len(seen) >= need {
						break
					}
					if err != nil {
						c.Close()
						return
					}
				}
				c.SetReadDeadline(time.Time{})
				if info, ok := parseClientHello(seen); ok && strings.HasSuffix(sniName(seen, info), blocked) {
					resets.Add(1)
					c.(*net.TCPConn).SetLinger(0)
					c.Close()
					return
				}
				srv := tls.Server(&replayConn{Conn: c, r: io.MultiReader(bytes.NewReader(seen), c)}, cfg)
				defer srv.Close()
				if err := srv.Handshake(); err != nil {
					return
				}
				br := bufio.NewReader(srv)
				for {
					req, err := http.ReadRequest(br)
					if err != nil {
						return
					}
					body := "merhaba " + req.Host
					fmt.Fprintf(srv, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
				}
			}(c)
		}
	}()
	return ln.Addr().String(), resets
}

// testEngine, bütün hedefleri verilen adrese yönlendiren bir Engine kurar.
func testEngine(t *testing.T, target string, strategy string) (*Engine, *[]string) {
	t.Helper()
	var logs []string
	d := net.Dialer{Timeout: 2 * time.Second}
	e, err := NewEngine(Options{
		Strategy: strategy,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, target)
		},
		Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	e.lookup = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	return e, &logs
}

func get(t *testing.T, proxyURL string, pool *x509.CertPool, target string) (string, error) {
	t.Helper()
	u, _ := url.Parse(proxyURL)
	c := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			Proxy:             http.ProxyURL(u),
			TLSClientConfig:   &tls.Config{RootCAs: pool},
			DisableKeepAlives: true,
		},
	}
	resp, err := c.Get(target)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func TestProxyLearnsBlockedHost(t *testing.T) {
	cert, pool := testCert(t, "engelli.test", "alt.engelli.test", "serbest.test")
	addr, resets := censoredServer(t, cert, "engelli.test")
	e, logs := testEngine(t, addr, "")
	p, err := ListenProxy(e, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	for _, scheme := range []string{"http", "socks5"} {
		proxyURL := fmt.Sprintf("%s://%s", scheme, p.Addr())

		body, err := get(t, proxyURL, pool, "https://serbest.test/")
		if err != nil || body != "merhaba serbest.test" {
			t.Fatalf("%s serbest site: %q, %v", scheme, body, err)
		}
		body, err = get(t, proxyURL, pool, "https://engelli.test/")
		if err != nil || body != "merhaba engelli.test" {
			t.Fatalf("%s engelli site: %q, %v", scheme, body, err)
		}
	}
	if got := e.Learned()["engelli.test"]; got != "kayit" {
		t.Errorf("öğrenilen yöntem %q, beklenen kayit (günlük: %v)", got, *logs)
	}
	if _, ok := e.Learned()["serbest.test"]; ok {
		t.Error("serbest site engelli sayıldı")
	}
	// İlk istek düz denenip kesilir; sonrakiler doğrudan öğrenilen
	// yöntemle gider. Alt alan adı da aynı kaydı kullanır.
	before := resets.Load()
	if before != 1 {
		t.Errorf("kesilen bağlantı sayısı %d, beklenen 1", before)
	}
	body, err := get(t, "http://"+p.Addr().String(), pool, "https://alt.engelli.test/")
	if err != nil || body != "merhaba alt.engelli.test" {
		t.Fatalf("alt alan adı: %q, %v", body, err)
	}
	if resets.Load() != before {
		t.Error("öğrenilen yöntem alt alan adında kullanılmadı")
	}
}

func TestFixedStrategy(t *testing.T) {
	cert, pool := testCert(t, "engelli.test")
	addr, resets := censoredServer(t, cert, "engelli.test")
	e, _ := testEngine(t, addr, "kayit")
	p, err := ListenProxy(e, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	body, err := get(t, "http://"+p.Addr().String(), pool, "https://engelli.test/")
	if err != nil || body != "merhaba engelli.test" {
		t.Fatalf("sabit yöntem: %q, %v", body, err)
	}
	// Sabit yöntemde düz deneme yapılmaz; hiçbir bağlantı kesilmemeli.
	if resets.Load() != 0 {
		t.Errorf("sabit yöntemde düz deneme yapıldı (%d kesinti)", resets.Load())
	}
	if _, err := NewEngine(Options{Strategy: "yok-boyle"}); err == nil {
		t.Error("bilinmeyen yöntem kabul edildi")
	}
}

func TestPlainHTTPAndLocal(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "düz %s %s", r.Host, r.URL.Path)
	}))
	e, _ := testEngine(t, ln.Addr().String(), "")
	p, err := ListenProxy(e, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	body, err := get(t, "http://"+p.Addr().String(), nil, "http://ornek.test/yol")
	if err != nil || body != "düz ornek.test /yol" {
		t.Fatalf("şifresiz http: %q, %v", body, err)
	}

	resp, err := http.Get("http://" + p.Addr().String() + "/proxy.pac")
	if err != nil {
		t.Fatal(err)
	}
	pac, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(pac), "PROXY "+p.Addr().String()+"; DIRECT") {
		t.Errorf("PAC beklenen proxy satırını içermiyor:\n%s", pac)
	}
}

// Önce sunucunun konuştuğu protokoller (SSH, SMTP) beklemeden geçmeli.
func TestServerSpeaksFirst(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				io.WriteString(c, "220 hazir\r\n")
				line, _ := bufio.NewReader(c).ReadString('\n')
				io.WriteString(c, "250 "+line)
			}()
		}
	}()
	e, _ := testEngine(t, ln.Addr().String(), "")
	a, b := net.Pipe()
	go e.HandleTCP(b, "127.0.0.1", 25)
	a.SetDeadline(time.Now().Add(3 * time.Second))
	br := bufio.NewReader(a)
	if line, err := br.ReadString('\n'); err != nil || line != "220 hazir\r\n" {
		t.Fatalf("karşılama: %q, %v", line, err)
	}
	io.WriteString(a, "EHLO test\r\n")
	if line, err := br.ReadString('\n'); err != nil || line != "250 EHLO test\r\n" {
		t.Fatalf("yanıt: %q, %v", line, err)
	}
	a.Close()
}

// Engelli olduğu bildirilen sitede düz bağlantı hiç denenmeden sıradaki
// yöntem tutmalı; başka sitelerin sırası değişmemeli.
func TestMarkBlockedSkipsPlain(t *testing.T) {
	cert, pool := testCert(t, "www.engelli.test")
	addr, resets := censoredServer(t, cert, "engelli.test")
	e, _ := testEngine(t, addr, "")
	e.MarkBlocked("gateway.engelli.test")

	if got := e.order(learnKey("www.engelli.test")); len(got) != len(e.ladder) || got[len(got)-1] != 0 {
		t.Fatalf("düz bağlantı sonda olmalı: %v", got)
	}
	if got := e.order("baska.test"); got[0] != 0 {
		t.Fatalf("başka sitede düz bağlantı başta olmalı: %v", got)
	}

	p, err := ListenProxy(e, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := get(t, "http://"+p.Addr().String(), pool, "https://www.engelli.test/"); err != nil {
		t.Fatal(err)
	}
	if n := resets.Load(); n != 0 {
		t.Fatalf("düz bağlantı denendi (%d kesinti)", n)
	}
	// Düz bağlantı tuttuysa site artık engelli sayılmaz.
	e.learn("engelli.test", "www.engelli.test", 0)
	if got := e.order("engelli.test"); got[0] != 0 {
		t.Fatalf("engel kalkınca düz bağlantı başa dönmeli: %v", got)
	}
}

// DoH'a giden paketlerin yanıtsız düşürüldüğü bir ağ: bağlantı ctx bitene
// kadar asılı kalır.
func silentDial(ctx context.Context, network, addr string) (net.Conn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestLookupFallsBackWhenDoHSilent(t *testing.T) {
	r := NewResolver(silentDial)
	want := netip.MustParseAddr("93.184.215.14")
	r.system = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("195.175.254.2"), want}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	began := time.Now()
	ips, err := r.LookupIP(ctx, "ornek.com")
	took := time.Since(began)
	if err != nil || len(ips) != 1 || ips[0] != want {
		t.Fatalf("ips %v err %v (engel sayfası atılmalı)", ips, err)
	}
	if took > systemDelay+time.Second {
		t.Fatalf("ilk sorgu %v sürdü", took)
	}
	// DoH'un yanıtsız kaldığı anlaşılınca sonraki sorgular beklemez.
	time.Sleep(9 * time.Second)
	began = time.Now()
	if _, err := r.LookupIP(ctx, "baska.com"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 300*time.Millisecond {
		t.Fatalf("DoH yanıtsızken sorgu %v sürdü", took)
	}
}

func TestLookupPrefersDoH(t *testing.T) {
	r := NewResolver(nil)
	r.DoH = nil
	r.Plain = nil
	called := false
	r.system = func(ctx context.Context, host string) ([]netip.Addr, error) {
		called = true
		return []netip.Addr{netip.MustParseAddr("10.0.0.1")}, nil
	}
	// DoH tanımlı değilse hata hemen döner, sistem çözücüsü kullanılır.
	ips, err := r.LookupIP(context.Background(), "yerel.lan")
	if err != nil || !called || len(ips) != 1 {
		t.Fatalf("ips %v err %v called %v", ips, err, called)
	}
	// IP yazılmış adlar hiç sorulmaz.
	called = false
	if ips, _ := r.LookupIP(context.Background(), "[::ffff:1.2.3.4]"); len(ips) != 1 || ips[0].String() != "1.2.3.4" || called {
		t.Fatalf("IP adı: %v", ips)
	}
}

func TestKnownBlockedSkipsPlain(t *testing.T) {
	e, err := NewEngine(Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gateway.discord.gg", "discord.com", "www.wattpad.com"} {
		if got := e.order(learnKey(name)); got[0] == 0 || got[len(got)-1] != 0 {
			t.Errorf("%s: düz bağlantı sonda olmalı: %v", name, got)
		}
	}
	if got := e.order(learnKey("github.com")); got[0] != 0 {
		t.Errorf("engelsiz sitede düz bağlantı başta olmalı: %v", got)
	}
}

func TestStatusPageLocalOnly(t *testing.T) {
	e, _ := NewEngine(Options{})
	p, err := ListenProxy(e, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ask := func(host, path string) int {
		c, err := net.Dial("tcp", p.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", path, host)
		resp, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, h := range []string{p.Addr().String(), "localhost:1923", "[::1]:1923"} {
		if code := ask(h, "/proxy.pac"); code != 200 {
			t.Errorf("%s: %d", h, code)
		}
	}
	for _, h := range []string{"saldirgan.example:1923", "192.168.1.5:1923"} {
		if code := ask(h, "/"); code != 403 {
			t.Errorf("%s: %d, 403 beklenirdi", h, code)
		}
	}
}
