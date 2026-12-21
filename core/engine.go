package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

const (
	// Son deneme dışındaki denemelerde sunucudan ilk bayt için beklenen süre.
	attemptTimeout = 3 * time.Second
	// Son denemede beklenen süre.
	finalTimeout = 30 * time.Second
	// ClientHello'nun kalanı için beklenen süre.
	helloTimeout = 2 * time.Second
)

// DialFunc, dışarıya bağlantı açan fonksiyondur.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Options, Engine ayarlarıdır. Hepsi isteğe bağlıdır.
type Options struct {
	// Dial, dışarı çıkan bütün bağlantılar için kullanılır. Telefonda VPN
	// tünelinin dışında kalan bir dialer verilir.
	Dial DialFunc
	// Strategy boşsa yöntem site başına otomatik bulunur. Doluysa bütün
	// TLS bağlantılarına doğrudan bu yöntem uygulanır.
	Strategy string
	// Logf, olay günlüğü içindir.
	Logf func(format string, args ...any)
}

// Engine, bağlantıları karşıya taşır ve gerektiğinde ilk paketi sağlayıcının
// tanıyamayacağı biçimde yollar.
type Engine struct {
	Resolver *Resolver

	ladder []Strategy
	dial   DialFunc
	lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	logf   func(format string, args ...any)

	mu      sync.Mutex
	learned map[string]int
	blocked map[string]bool
}

// NewEngine, verilen ayarlarla bir Engine kurar.
func NewEngine(o Options) (*Engine, error) {
	if o.Dial == nil {
		d := &net.Dialer{Timeout: 8 * time.Second}
		o.Dial = d.DialContext
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	e := &Engine{
		Resolver: NewResolver(o.Dial),
		ladder:   Strategies,
		dial:     o.Dial,
		logf:     o.Logf,
		learned:  make(map[string]int),
		blocked:  make(map[string]bool),
	}
	for _, name := range knownBlocked {
		e.blocked[name] = true
	}
	e.lookup = e.Resolver.LookupIP
	if o.Strategy != "" && o.Strategy != "oto" {
		s, ok := StrategyByName(o.Strategy)
		if !ok {
			return nil, errors.New("bilinmeyen yöntem: " + o.Strategy)
		}
		e.ladder = []Strategy{s}
	}
	return e, nil
}

// Learned, yöntem gerektiren siteleri ve tutan yöntemin adını döner.
func (e *Engine) Learned() map[string]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]string, len(e.learned))
	for k, i := range e.learned {
		out[k] = e.ladder[i].Name
	}
	return out
}

// LearnedList, Learned'in sıralı ve okunur hali: "site → yöntem".
func (e *Engine) LearnedList() []string {
	m := e.Learned()
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+" → "+v)
	}
	sort.Strings(out)
	return out
}

// DialHost, adı çözer ve hedefe düz bir TCP bağlantısı açar.
func (e *Engine) DialHost(ctx context.Context, host string, port int) (net.Conn, error) {
	ips, err := e.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) > 3 {
		ips = ips[:3]
	}
	var lastErr error
	for _, ip := range ips {
		c, err := e.dial(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
		if err == nil {
			return c, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

// Dial, motorun dışarı çıkan dialer'ıyla bağlantı açar.
func (e *Engine) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	return e.dial(ctx, network, addr)
}

// blockPages, sağlayıcıların DNS'te engelli adlar için döndürdüğü engel
// sayfası adresleridir. Tünel açılmadan önce önbelleğe girmiş bir yanıt
// yüzünden uygulama buraya bağlanmaya çalışabilir.
var blockPages = map[string]bool{
	"195.175.254.2":        true, // Türk Telekom
	"2a01:358:4014:a00::3": true, // Türk Telekom, IPv6
}

// knownBlocked, Türkiye'de engelli olduğu bilinen sitelerdir. Bunlarda düz
// bağlantı en sona bırakılır: engel bağlantıyı sessizce yuttuğu için düz
// bağlantı denenirse program açıldıktan sonraki ilk bağlantı attemptTimeout
// kadar gecikir (Discord'un açılışı yavaşlar). Engel kalkarsa da zararı
// yoktur; yöntemler engelsiz sitede de çalışır.
var knownBlocked = []string{
	"discord.com", "discord.gg", "discordapp.com", "discord.co",
	"roblox.com", "wattpad.com", "pastebin.com",
}

// IsBlockPage, adresin bilinen bir engel sayfası olup olmadığını söyler.
func IsBlockPage(ip string) bool { return blockPages[ip] }

// BlockPages, bilinen engel sayfası adresleridir.
func BlockPages() []string {
	out := make([]string, 0, len(blockPages))
	for ip := range blockPages {
		out = append(out, ip)
	}
	sort.Strings(out)
	return out
}

// SiteKey, bir adın ait olduğu siteyi verir: www.discord.com ve
// gateway.discord.gg gibi alt adlar discord.com ve discord.gg olur.
func SiteKey(name string) string { return learnKey(name) }

// prefixConn, önceden okunmuş veriyi yeniden okutur.
type prefixConn struct {
	net.Conn
	pre []byte
}

func (p *prefixConn) Read(b []byte) (int, error) {
	if len(p.pre) > 0 {
		n := copy(b, p.pre)
		p.pre = p.pre[n:]
		return n, nil
	}
	return p.Conn.Read(b)
}

func (p *prefixConn) CloseWrite() error {
	if cw, ok := p.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return p.Conn.Close()
}

// sniffName, bağlantının ilk verisinden hedef adı (SNI ya da Host) çıkarır.
// Okunan veri kaybolmaz; dönen bağlantı onu yeniden verir.
func sniffName(c net.Conn) (string, net.Conn) {
	c.SetReadDeadline(time.Now().Add(attemptTimeout))
	buf := make([]byte, 16*1024)
	n, err := c.Read(buf)
	c.SetReadDeadline(time.Time{})
	first := buf[:n]
	if err != nil || n == 0 {
		return "", &prefixConn{Conn: c, pre: first}
	}
	if looksLikeTLS(first) {
		first = readHello(c, first)
	}
	name := ""
	if info, ok := parseClientHello(first); ok {
		name = sniName(first, info)
	} else if looksLikeHTTP(first) {
		name = httpHost(first)
	}
	return name, &prefixConn{Conn: c, pre: first}
}

// HandleTCP, istemci bağlantısını host:port'a taşır. Bağlantıları kapatır.
func (e *Engine) HandleTCP(client net.Conn, host string, port int) {
	if blockPages[host] {
		// Hedef, sağlayıcının engel sayfası. Asıl adı ilk veriden öğren
		// ve gerçek adrese bağlan.
		name, c := sniffName(client)
		client = c
		if name != "" {
			host = name
		}
	}
	redial := func(ctx context.Context) (net.Conn, error) {
		return e.DialHost(ctx, host, port)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	up, err := redial(ctx)
	cancel()
	if err != nil {
		client.Close()
		return
	}
	e.Relay(client, up, redial, host)
}

type firstRead struct {
	buf []byte
	err error
}

// readFirst, bağlantıdan gelen ilk veriyi arka planda okur.
func readFirst(c net.Conn) <-chan firstRead {
	ch := make(chan firstRead, 1)
	go func() {
		buf := make([]byte, 16*1024)
		n, err := c.Read(buf)
		ch <- firstRead{buf[:n], err}
	}()
	return ch
}

// Relay, istemci ile açılmış bir hedef bağlantısı arasında veri taşır. İlk
// istemci verisi bir TLS ClientHello ise ve sunucudan yanıt gelmeden bağlantı
// kesilirse, redial ile yeniden bağlanıp sıradaki yöntemi dener. İstemci bu
// denemeleri görmez. hint, günlükte ve öğrenme anahtarında SNI yoksa
// kullanılacak addır.
func (e *Engine) Relay(client, up net.Conn, redial func(context.Context) (net.Conn, error), hint string) {
	cFirst := readFirst(client)
	uFirst := readFirst(up)

	var first []byte
	select {
	case u := <-uFirst:
		// Önce sunucu konuştu (SSH, SMTP...) ya da bağlantı hemen kapandı.
		if len(u.buf) > 0 {
			if _, err := client.Write(u.buf); err != nil {
				u.err = err
			}
		}
		if u.err != nil {
			client.Close()
			up.Close()
			return
		}
		pipe(client, up, cFirst, nil)
		return
	case c := <-cFirst:
		if len(c.buf) == 0 {
			client.Close()
			up.Close()
			return
		}
		first = c.buf
		if c.err != nil {
			// İstemci veriyi yollayıp kapattı; elimizdekini ilet.
			up.Write(first)
			client.Close()
			up.Close()
			return
		}
	}

	if looksLikeTLS(first) {
		first = readHello(client, first)
	}
	info, isHello := parseClientHello(first)
	if !isHello {
		var err error
		if looksLikeHTTP(first) {
			err = sendHTTP(up, first)
		} else {
			_, err = up.Write(first)
		}
		if err != nil {
			client.Close()
			up.Close()
			return
		}
		pipe(client, up, nil, uFirst)
		return
	}

	name := sniName(first, info)
	key := learnKey(name)
	order := e.order(key)
	reason := "hiçbir yöntem tutmadı"
	var tried []string
	for n, idx := range order {
		s := e.ladder[idx]
		final := n == len(order)-1
		if up == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			var err error
			up, err = redial(ctx)
			cancel()
			if err != nil {
				reason = "yeniden bağlanılamadı: " + err.Error()
				break
			}
			uFirst = readFirst(up)
		}
		wait := attemptTimeout
		if final {
			wait = finalTimeout
		}
		var u firstRead
		began, result := time.Now(), "yanıtsız"
		if err := s.send(up, first); err == nil {
			t := time.NewTimer(wait)
			select {
			case u = <-uFirst:
				result = "kesildi"
			case <-t.C:
			}
			t.Stop()
		} else {
			result = "gönderilemedi"
		}
		ok := len(u.buf) > 0
		// Yöntem uygulanmışken gelen TLS uyarısı, sunucunun bu biçimi
		// kabul etmediğini gösterir; sıradakine geç.
		if ok && !final && !s.plain() && u.buf[0] == 0x15 {
			ok = false
			result = "TLS uyarısı"
		}
		if ok {
			e.learn(key, name, idx)
			if _, err := client.Write(u.buf); err != nil || u.err != nil {
				client.Close()
				up.Close()
				return
			}
			pipe(client, up, nil, nil)
			return
		}
		tried = append(tried, fmt.Sprintf("%s %s %.1f sn", s.Name, result, time.Since(began).Seconds()))
		up.Close()
		up = nil
	}
	if up != nil {
		up.Close()
	}
	client.Close()
	if hint != "" && hint != name {
		name += " (" + hint + ")"
	}
	if len(tried) > 0 {
		reason += " [" + strings.Join(tried, ", ") + "]"
	}
	e.logf("%s: %s", name, reason)
}

// readHello, TLS kaydının tamamı gelene kadar okumayı sürdürür.
func readHello(c net.Conn, first []byte) []byte {
	deadline := time.Now().Add(helloTimeout)
	c.SetReadDeadline(deadline)
	defer c.SetReadDeadline(time.Time{})
	buf := make([]byte, 16*1024)
	for {
		if len(first) >= tlsRecordHeader {
			need := tlsRecordNeed(first)
			if need == 0 || len(first) >= need {
				return first
			}
		}
		n, err := c.Read(buf)
		first = append(first, buf[:n]...)
		if err != nil {
			return first
		}
	}
}

// learnKey, öğrenilen yöntemin hangi ad altında saklanacağını verir. Aynı
// sitenin alt alan adları tek kayıt paylaşır.
func learnKey(name string) string {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	if d, err := publicsuffix.EffectiveTLDPlusOne(name); err == nil {
		return d
	}
	return name
}

// MarkBlocked, engelli olduğu başka yoldan anlaşılmış bir siteyi bildirir.
// Motor bu sitede düz bağlantıyı başta değil en sonda dener; böylece
// sessizce yutulan bağlantıda attemptTimeout kadar beklenmez.
func (e *Engine) MarkBlocked(name string) {
	if key := learnKey(name); key != "" {
		e.mu.Lock()
		e.blocked[key] = true
		e.mu.Unlock()
	}
}

// order, bir site için yöntemlerin deneneceği sırayı verir: önce daha önce
// tutan yöntem, sonra kalanlar. Engelli olduğu bilinen sitede düz bağlantı
// en sondadır.
func (e *Engine) order(key string) []int {
	e.mu.Lock()
	k, ok := e.learned[key]
	blocked := e.blocked[key]
	e.mu.Unlock()
	var last []int
	out := make([]int, 0, len(e.ladder))
	if ok && k < len(e.ladder) {
		out = append(out, k)
	}
	for i := range e.ladder {
		if ok && i == k {
			continue
		}
		if blocked && e.ladder[i].plain() {
			last = append(last, i)
			continue
		}
		out = append(out, i)
	}
	return append(out, last...)
}

func (e *Engine) learn(key, name string, idx int) {
	e.mu.Lock()
	old, had := e.learned[key]
	switch {
	case e.ladder[idx].plain() && len(e.ladder) > 1:
		// Düz bağlantı tuttuysa kayıt gerekmez; eski kayıt varsa sil.
		delete(e.learned, key)
		delete(e.blocked, key)
	default:
		e.learned[key] = idx
	}
	e.mu.Unlock()
	if !e.ladder[idx].plain() && (!had || old != idx) {
		e.logf("%s engelli, \"%s\" yöntemiyle açıldı", name, e.ladder[idx].Name)
	}
}

// pipe, iki bağlantı arasında çift yönlü kopyalar. cPending ve uPending,
// daha önce başlatılmış ve henüz tüketilmemiş ilk okumalardır.
func pipe(client, up net.Conn, cPending, uPending <-chan firstRead) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn, pending <-chan firstRead) {
		defer func() { done <- struct{}{} }()
		if pending != nil {
			f := <-pending
			if len(f.buf) > 0 {
				if _, err := dst.Write(f.buf); err != nil {
					return
				}
			}
			if f.err != nil {
				closeWrite(dst)
				return
			}
		}
		io.Copy(dst, src)
		closeWrite(dst)
	}
	go cp(up, client, cPending)
	go cp(client, up, uPending)
	<-done
	// Bir yön bitti; diğerinin kalan veriyi boşaltması için kısa süre tanı.
	t := time.NewTimer(20 * time.Second)
	select {
	case <-done:
	case <-t.C:
	}
	t.Stop()
	client.Close()
	up.Close()
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		cw.CloseWrite()
		return
	}
	c.Close()
}
