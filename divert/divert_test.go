package divert

import (
	"crypto/tls"
	"encoding/binary"
	"math/rand"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

var (
	appIP    = netip.MustParseAddr("192.168.1.20")
	serverIP = netip.MustParseAddr("162.159.137.232")
	otherIP  = netip.MustParseAddr("142.250.187.110")
)

// tcp4, verilen alanlarla bir IPv4/TCP paketi kurar.
func tcp4(src, dst netip.Addr, sport, dport uint16, flags byte, data []byte) []byte {
	b := make([]byte, 40+len(data))
	b[0] = 0x45
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	b[8] = 128
	b[9] = protoTCP
	s, d := src.As4(), dst.As4()
	copy(b[12:16], s[:])
	copy(b[16:20], d[:])
	binary.BigEndian.PutUint16(b[20:], sport)
	binary.BigEndian.PutUint16(b[22:], dport)
	b[32] = 5 << 4
	b[33] = flags
	copy(b[40:], data)
	return b
}

// udp, verilen alanlarla bir IPv4 ya da IPv6 UDP paketi kurar.
func udp(src, dst netip.Addr, sport, dport uint16, data []byte) []byte {
	var b []byte
	l4 := 20
	if src.Is6() {
		l4 = 40
		b = make([]byte, l4+8+len(data))
		b[0] = 0x60
		binary.BigEndian.PutUint16(b[4:], uint16(8+len(data)))
		b[6] = protoUDP
		b[7] = 64
		s, d := src.As16(), dst.As16()
		copy(b[8:24], s[:])
		copy(b[24:40], d[:])
	} else {
		b = make([]byte, l4+8+len(data))
		b[0] = 0x45
		binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
		b[8] = 64
		b[9] = protoUDP
		s, d := src.As4(), dst.As4()
		copy(b[12:16], s[:])
		copy(b[16:20], d[:])
	}
	binary.BigEndian.PutUint16(b[l4:], sport)
	binary.BigEndian.PutUint16(b[l4+2:], dport)
	binary.BigEndian.PutUint16(b[l4+4:], uint16(8+len(data)))
	copy(b[l4+8:], data)
	return b
}

func newTestRedirector() *redirector {
	return &redirector{set: newIPSet(maxRedirect, serverIP), flows: newFlowTable(), proxyPort: 1924}
}

func TestParseFields(t *testing.T) {
	b := tcp4(appIP, serverIP, 50000, 443, tcpSYN, []byte("merhaba"))
	p, ok := parse(b)
	if !ok {
		t.Fatal("çözülemedi")
	}
	if p.srcIP() != appIP || p.dstIP() != serverIP || p.srcPort() != 50000 || p.dstPort() != 443 {
		t.Fatalf("alanlar yanlış: %v:%d -> %v:%d", p.srcIP(), p.srcPort(), p.dstIP(), p.dstPort())
	}
	if p.tcpFlags() != tcpSYN || string(p.payload()) != "merhaba" {
		t.Fatalf("bayrak ya da veri yanlış")
	}
}

func TestParseNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	seed := tcp4(appIP, serverIP, 1, 443, tcpACK, []byte("veri"))
	for i := 0; i < 20000; i++ {
		b := append([]byte(nil), seed...)
		for j := 0; j < 1+rng.Intn(4); j++ {
			b[rng.Intn(len(b))] = byte(rng.Intn(256))
		}
		b = b[:rng.Intn(len(b)+1)]
		if p, ok := parse(b); ok {
			_ = p.payload()
			_, _ = p.srcIP(), p.dstIP()
		}
		newTestRedirector().process(b)
	}
}

// Uygulamanın paketi motora, motorun yanıtı uygulamaya, sunucudan
// geliyormuş gibi gitmeli.
func TestReflectRoundTrip(t *testing.T) {
	r := newTestRedirector()

	syn := tcp4(appIP, serverIP, 50000, 443, tcpSYN, nil)
	if got := r.process(syn); got != actToProxy {
		t.Fatalf("SYN: %v", got)
	}
	p, _ := parse(syn)
	if p.srcIP() != serverIP || p.dstIP() != appIP || p.srcPort() != 50000 || p.dstPort() != 1924 {
		t.Fatalf("motora giden paket yanlış: %v:%d -> %v:%d", p.srcIP(), p.srcPort(), p.dstIP(), p.dstPort())
	}

	// Motorun SYN-ACK'i: yerel:1924 -> sunucu:50000
	synack := tcp4(appIP, serverIP, 1924, 50000, tcpSYN|tcpACK, nil)
	if got := r.process(synack); got != actToApp {
		t.Fatalf("SYN-ACK: %v", got)
	}
	p, _ = parse(synack)
	if p.srcIP() != serverIP || p.dstIP() != appIP || p.srcPort() != 443 || p.dstPort() != 50000 {
		t.Fatalf("uygulamaya giden paket yanlış: %v:%d -> %v:%d", p.srcIP(), p.srcPort(), p.dstIP(), p.dstPort())
	}

	data := tcp4(appIP, serverIP, 50000, 443, tcpACK, []byte{0x16, 0x03, 0x01})
	if got := r.process(data); got != actToProxy {
		t.Fatalf("veri: %v", got)
	}
}

// Listeye eklenmeden önce açılmış bağlantılar ve listede olmayan adresler
// olduğu gibi geçmeli.
func TestPassesOtherTraffic(t *testing.T) {
	r := newTestRedirector()
	cases := map[string][]byte{
		"SYN olmadan başlamış bağlantı": tcp4(appIP, serverIP, 50001, 443, tcpACK, []byte("x")),
		"listede olmayan adres":         tcp4(appIP, otherIP, 50002, 443, tcpSYN, nil),
		"motordan bilinmeyen bağlantı":  tcp4(appIP, serverIP, 1924, 50003, tcpACK, nil),
		"başka port":                    tcp4(appIP, serverIP, 50004, 80, tcpSYN, nil),
		"başka adrese QUIC":             udp(appIP, otherIP, 50005, 443, []byte("q")),
	}
	for name, b := range cases {
		orig := append([]byte(nil), b...)
		if got := r.process(b); got != actPass {
			t.Errorf("%s: %v", name, got)
		}
		if string(orig) != string(b) {
			t.Errorf("%s: geçen paket değişmiş", name)
		}
	}
	if got := r.process(udp(appIP, serverIP, 50006, 443, []byte("q"))); got != actDrop {
		t.Errorf("engelli adrese QUIC atılmalı: %v", got)
	}
}

func TestFlowSweep(t *testing.T) {
	ft := newFlowTable()
	now := time.Unix(1000, 0)
	ft.now = func() time.Time { return now }
	a := flowKey{appIP, 1, serverIP}
	b := flowKey{appIP, 2, serverIP}
	ft.open(a)
	ft.open(b)
	ft.touch(a, true)
	now = now.Add(2 * time.Minute)
	ft.touch(b, false)
	ft.sweep()
	if ft.has(a) || !ft.has(b) {
		t.Fatalf("kapanan silinmeli, açık kalmalı: a=%v b=%v", ft.has(a), ft.has(b))
	}
}

func TestIPSet(t *testing.T) {
	fixed := netip.MustParseAddr("195.175.254.2")
	s := newIPSet(3, fixed, netip.MustParseAddr("2a01:358:4014:a00::3"))
	now := time.Unix(0, 0)
	s.now = func() time.Time { now = now.Add(time.Second); return now }
	a, b, c := netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("2.2.2.2"), netip.MustParseAddr("3.3.3.3")
	if !s.add(a) || !s.add(b) || s.add(b) {
		t.Fatal("ilk ekleme değişiklik, tekrarı değil")
	}
	if s.add(netip.MustParseAddr("2001:db8::1")) {
		t.Fatal("IPv6 eklenmemeli")
	}
	s.add(c) // sınır 3: sabit + 2; en eski (a) düşer
	if s.has(a) || !s.has(b) || !s.has(c) || !s.has(fixed) {
		t.Fatalf("düşürme yanlış: %v", s.list())
	}
	if !s.has(netip.MustParseAddr("::ffff:195.175.254.2")) {
		t.Fatal("IPv4'e eşlenmiş adres de tanınmalı")
	}
}

func TestRedirectFilter(t *testing.T) {
	f := redirectFilter([]netip.Addr{serverIP, netip.MustParseAddr("2001:db8::1")}, 1924)
	for _, want := range []string{"ip.DstAddr == 162.159.137.232", "tcp.SrcPort == 1924", "ip.TTL != 117", "udp.DstPort == 443"} {
		if !strings.Contains(f, want) {
			t.Errorf("filtrede %q yok: %s", want, f)
		}
	}
	if strings.Contains(f, "2001:db8") {
		t.Error("IPv6 adres filtreye girmemeli")
	}
	if f := redirectFilter(nil, 1924); f != "(outbound and tcp and tcp.SrcPort == 1924)" {
		t.Errorf("boş liste: %s", f)
	}
	if strings.Count(sniffFilter(true), "117") != 2 {
		t.Error("öğrenme filtresi kendi bağlantılarını dışlamalı")
	}
}

func dnsResponse(t *testing.T, id uint16, name string, typ dnsmessage.Type, answers ...dnsmessage.Resource) []byte {
	t.Helper()
	n := dnsmessage.MustNewName(name + ".")
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{{Name: n, Type: typ, Class: dnsmessage.ClassINET}},
		Answers:   answers,
	}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func rr(name string, body dnsmessage.ResourceBody) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name + "."), Class: dnsmessage.ClassINET, TTL: 300},
		Body:   body,
	}
}

func TestDNSBlockPage(t *testing.T) {
	poisoned := dnsResponse(t, 7, "discord.com", dnsmessage.TypeA, rr("discord.com", &dnsmessage.AResource{A: [4]byte{195, 175, 254, 2}}))
	poisoned6 := dnsResponse(t, 8, "discord.com", dnsmessage.TypeAAAA,
		rr("discord.com", &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2a01:358:4014:a00::3").As16()}))
	clean := dnsResponse(t, 9, "example.com", dnsmessage.TypeA, rr("example.com", &dnsmessage.AResource{A: [4]byte{93, 184, 215, 14}}))
	if !hasBlockPage(poisoned) || !hasBlockPage(poisoned6) || hasBlockPage(clean) {
		t.Fatal("engel sayfası tanıma yanlış")
	}
	name, typ, ok := dnsQuestion(poisoned)
	if !ok || name != "discord.com" || typ != dnsmessage.TypeA {
		t.Fatalf("soru: %q %v %v", name, typ, ok)
	}
	q, err := queryFor(poisoned)
	if err != nil {
		t.Fatal(err)
	}
	var p dnsmessage.Parser
	h, err := p.Start(q)
	if err != nil || h.ID != 7 || h.Response {
		t.Fatalf("sorgu başlığı yanlış: %+v %v", h, err)
	}
	if qq, err := p.Question(); err != nil || qq.Name.String() != "discord.com." || qq.Type != dnsmessage.TypeA {
		t.Fatalf("sorgu sorusu yanlış: %v %v", qq, err)
	}
}

func TestKeepV4(t *testing.T) {
	fresh := dnsResponse(t, 3, "gateway.discord.gg", dnsmessage.TypeA,
		rr("gateway.discord.gg", &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("gw.discord.gg.")}),
		rr("gw.discord.gg", &dnsmessage.AResource{A: [4]byte{162, 159, 135, 234}}),
		rr("gw.discord.gg", &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2606:4700::6810:1").As16()}),
	)
	out, ips, err := keepV4(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || ips[0] != netip.MustParseAddr("162.159.135.234") {
		t.Fatalf("adresler: %v", ips)
	}
	got := answerIPs(out)
	if len(got) != 1 || !got[0].Is4() {
		t.Fatalf("IPv6 atılmalı: %v", got)
	}
	var m dnsmessage.Message
	if err := m.Unpack(out); err != nil || m.Header.ID != 3 || len(m.Answers) != 2 {
		t.Fatalf("yanıt bozuldu: %v %+v", err, m.Answers)
	}
}

func TestWithUDPPayload(t *testing.T) {
	for _, src := range []netip.Addr{netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("fe80::1")} {
		dst := appIP
		if src.Is6() {
			dst = netip.MustParseAddr("fe80::2")
		}
		p, ok := parse(udp(src, dst, 53, 51000, []byte("kısa")))
		if !ok {
			t.Fatal("çözülemedi")
		}
		long := []byte(strings.Repeat("uzun yanıt ", 20))
		q, ok := parse(p.withUDPPayload(long))
		if !ok {
			t.Fatalf("%v: yeni paket çözülemedi", src)
		}
		if string(q.payload()) != string(long) || q.srcPort() != 53 || q.dstPort() != 51000 || q.srcIP() != src {
			t.Fatalf("%v: yeni paket yanlış", src)
		}
		if int(binary.BigEndian.Uint16(q.b[q.l4+4:])) != 8+len(long) {
			t.Fatalf("%v: UDP uzunluğu yanlış", src)
		}
	}
}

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
		if len(buf) >= 5 && len(buf) >= 5+int(binary.BigEndian.Uint16(buf[3:5])) {
			return buf
		}
		if err != nil {
			t.Fatalf("ClientHello okunamadı: %v", err)
		}
	}
}

func TestSNIFromPrefix(t *testing.T) {
	hello := captureHello(t, "gateway.discord.gg")
	if got := sniFromPrefix(hello); got != "gateway.discord.gg" {
		t.Fatalf("ad: %q", got)
	}
	// Eksik kalan her uzunlukta ya doğru ad ya da boş dönmeli, çökmemeli.
	for i := range hello {
		if got := sniFromPrefix(hello[:i]); got != "" && got != "gateway.discord.gg" {
			t.Fatalf("%d bayt: %q", i, got)
		}
	}
	if sniFromPrefix([]byte("GET / HTTP/1.1\r\n")) != "" {
		t.Fatal("TLS olmayan veri")
	}
}

func TestLearner(t *testing.T) {
	l := newLearner()
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }
	hello := captureHello(t, "discord.com")

	l.hello(serverIP, 50000, 1, hello)
	now = now.Add(20 * time.Millisecond)
	if name, ok := l.rst(serverIP, 50000); !ok || name != "discord.com" {
		t.Fatalf("hemen gelen RST engel sayılmalı: %q %v", name, ok)
	}
	if _, ok := l.rst(serverIP, 50000); ok {
		t.Fatal("aynı bağlantı ikinci kez sayılmamalı")
	}
	l.hello(serverIP, 50001, 1, hello)
	now = now.Add(rstWindow + time.Second)
	if _, ok := l.rst(serverIP, 50001); ok {
		t.Fatal("geç gelen RST engel sayılmamalı")
	}
	if _, ok := l.rst(otherIP, 50002); ok {
		t.Fatal("ClientHello görülmemiş bağlantı")
	}
}

func TestNameSet(t *testing.T) {
	s := newNameSet()
	if !s.add("gateway.discord.gg") || s.add("cdn.discord.gg") {
		t.Fatal("aynı site bir kez eklenmeli")
	}
	if !s.has("discord.gg") || !s.has("media.discord.gg") || s.has("discord.com") {
		t.Fatal("site eşleşmesi yanlış")
	}
}

// Sağlayıcı RST yollamadan paketleri yutuyorsa Windows aynı ClientHello'yu
// yeniden gönderir; üçüncüsünde site engelli sayılır.
func TestLearnerStall(t *testing.T) {
	l := newLearner()
	hello := captureHello(t, "discord.com")

	for i := 1; i < stallSends; i++ {
		if _, stalled := l.hello(serverIP, 50000, 7, hello); stalled {
			t.Fatalf("%d. gönderimde erken karar", i)
		}
	}
	if name, stalled := l.hello(serverIP, 50000, 7, hello); !stalled || name != "discord.com" {
		t.Fatalf("yanıtsız bağlantı engel sayılmalı: %q %v", name, stalled)
	}
	// Farklı sıra numarası yeni bir pakettir (ör. HelloRetryRequest sonrası
	// ikinci ClientHello), yeniden gönderim değildir.
	for seq := uint32(1); seq < 10; seq++ {
		if _, stalled := l.hello(serverIP, 50001, seq, hello); stalled {
			t.Fatal("farklı paketler yeniden gönderim sayıldı")
		}
	}
	// ClientHello olmayan verinin yeniden gönderimi engel değildir.
	for i := 0; i < 2*stallSends; i++ {
		if _, stalled := l.hello(serverIP, 50002, 7, []byte{0x17, 3, 3, 0, 9, 1, 2, 3}); stalled {
			t.Fatal("uygulama verisi engel sayıldı")
		}
	}
}

func TestRSTReply(t *testing.T) {
	b := tcp4(appIP, serverIP, 50000, 443, tcpACK, []byte("merhaba"))
	binary.BigEndian.PutUint32(b[24:], 1000) // sıra
	binary.BigEndian.PutUint32(b[28:], 2000) // beklenen
	p, ok := parse(b)
	if !ok {
		t.Fatal("paket çözülemedi")
	}
	before := string(b)
	r, ok := parse(p.rstReply())
	if !ok {
		t.Fatal("RST çözülemedi")
	}
	if string(b) != before {
		t.Fatal("asıl paket değişti")
	}
	if r.srcIP() != serverIP || r.dstIP() != appIP || r.srcPort() != 443 || r.dstPort() != 50000 {
		t.Fatalf("adresler: %v:%d -> %v:%d", r.srcIP(), r.srcPort(), r.dstIP(), r.dstPort())
	}
	if r.tcpFlags() != tcpRST|tcpACK || len(r.payload()) != 0 {
		t.Fatalf("bayrak %x, veri %d", r.tcpFlags(), len(r.payload()))
	}
	if r.tcpSeq() != 2000 || binary.BigEndian.Uint32(r.b[r.l4+8:]) != 1007 {
		t.Fatalf("sıra %d, onay %d", r.tcpSeq(), binary.BigEndian.Uint32(r.b[r.l4+8:]))
	}
}
