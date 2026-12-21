package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// DoH sunucuları IP adresiyle yazılır: böylece ne sistem DNS'ine ne de
// SNI'ye ihtiyaç kalır.
var defaultDoH = []string{
	"https://1.1.1.1/dns-query",
	"https://8.8.8.8/dns-query",
	"https://9.9.9.9/dns-query",
	"https://1.0.0.1/dns-query",
}

// 53 dışındaki bir porttan düz DNS. DoH hiç çalışmazsa kullanılır.
var defaultPlainDNS = []string{"77.88.8.8:1253", "77.88.8.1:1253"}

// Resolver, adları sağlayıcının DNS'ine uğramadan çözer.
type Resolver struct {
	DoH   []string
	Plain []string

	dial   func(ctx context.Context, network, addr string) (net.Conn, error)
	client *http.Client
	// system, sistem çözücüsüdür; testlerde değiştirilir.
	system func(ctx context.Context, host string) ([]netip.Addr, error)

	mu      sync.Mutex
	cache   map[string]dnsEntry
	dohDown time.Time // bu ana kadar DoH çalışmıyor sayılır
}

const (
	// DoH bu süre içinde yanıt vermezse sistem çözücüsü de devreye girer.
	systemDelay = 1500 * time.Millisecond
	// DoH yanıtsız kalınca bu süre boyunca sistem çözücüsü baştan sorulur.
	dohDownFor = 60 * time.Second
)

type dnsEntry struct {
	msg     []byte
	expires time.Time
}

// NewResolver, verilen dial fonksiyonuyla dışarı çıkan bir çözücü kurar.
// dial nil ise sıradan bir net.Dialer kullanılır.
func NewResolver(dial func(ctx context.Context, network, addr string) (net.Conn, error)) *Resolver {
	if dial == nil {
		d := &net.Dialer{Timeout: 5 * time.Second}
		dial = d.DialContext
	}
	r := &Resolver{
		DoH:   defaultDoH,
		Plain: defaultPlainDNS,
		dial:  dial,
		cache: make(map[string]dnsEntry),
		system: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
	}
	r.client = &http.Client{
		Timeout: 6 * time.Second,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dial,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: 4 * time.Second,
		},
	}
	return r
}

// Exchange, ham bir DNS sorgusunu çözer ve ham yanıtı döner.
func (r *Resolver) Exchange(ctx context.Context, query []byte) ([]byte, error) {
	key, id, err := questionKey(query)
	if err != nil {
		return nil, err
	}
	if msg := r.cached(key); msg != nil {
		msg[0], msg[1] = id[0], id[1]
		return msg, nil
	}
	msg, err := r.race(ctx, query)
	if err != nil {
		return nil, err
	}
	r.store(key, msg)
	out := append([]byte(nil), msg...)
	out[0], out[1] = id[0], id[1]
	return out, nil
}

// race, sunucuları kısa aralıklarla sırayla devreye sokar; ilk yanıt kazanır.
func (r *Resolver) race(ctx context.Context, query []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	type result struct {
		msg []byte
		err error
	}
	var tries []func() ([]byte, error)
	for _, u := range r.DoH {
		tries = append(tries, func() ([]byte, error) { return r.doh(ctx, u, query) })
	}
	for _, a := range r.Plain {
		tries = append(tries, func() ([]byte, error) { return r.plain(ctx, a, query) })
	}
	if len(tries) == 0 {
		return nil, errors.New("dns: sunucu tanımlı değil")
	}

	ch := make(chan result, len(tries))
	next := 0
	launch := func() {
		f := tries[next]
		next++
		go func() {
			m, err := f()
			ch <- result{m, err}
		}()
	}
	launch()
	pending := 1
	stagger := time.NewTimer(700 * time.Millisecond)
	defer stagger.Stop()
	var lastErr error
	for pending > 0 {
		select {
		case res := <-ch:
			pending--
			if res.err == nil {
				return res.msg, nil
			}
			lastErr = res.err
			if next < len(tries) {
				launch()
				pending++
				stagger.Reset(700 * time.Millisecond)
			}
		case <-stagger.C:
			if next < len(tries) {
				launch()
				pending++
				stagger.Reset(700 * time.Millisecond)
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (r *Resolver) doh(ctx context.Context, url string, query []byte) ([]byte, error) {
	// RFC 8484: önbellek dostu olsun diye kimlik sıfırlanır.
	q := append([]byte(nil), query...)
	q[0], q[1] = 0, 0
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(q))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("dns: %s durum %d", url, resp.StatusCode)
	}
	msg, err := io.ReadAll(io.LimitReader(resp.Body, 65535))
	if err != nil {
		return nil, err
	}
	if len(msg) < 12 {
		return nil, errors.New("dns: kısa yanıt")
	}
	return msg, nil
}

func (r *Resolver) plain(ctx context.Context, addr string, query []byte) ([]byte, error) {
	c, err := r.dial(ctx, "udp", addr)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Write(query); err != nil {
		return nil, err
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		return nil, err
	}
	if n < 12 || buf[0] != query[0] || buf[1] != query[1] {
		return nil, errors.New("dns: beklenmeyen yanıt")
	}
	return buf[:n], nil
}

func (r *Resolver) cached(key string) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.cache[key]
	if !ok {
		return nil
	}
	if time.Now().After(e.expires) {
		delete(r.cache, key)
		return nil
	}
	return append([]byte(nil), e.msg...)
}

func (r *Resolver) store(key string, msg []byte) {
	ttl := responseTTL(msg)
	if ttl <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cache) > 4096 {
		now := time.Now()
		for k, e := range r.cache {
			if now.After(e.expires) {
				delete(r.cache, k)
			}
		}
		if len(r.cache) > 4096 {
			r.cache = make(map[string]dnsEntry)
		}
	}
	r.cache[key] = dnsEntry{msg: append([]byte(nil), msg...), expires: time.Now().Add(ttl)}
}

// LookupIP, adın IPv4 adreslerini, yoksa IPv6 adreslerini döner. Önce DoH
// sorulur. DoH bir sonuç vermezse (ör. yalnızca yerel ağda bilinen adlar) ya
// da systemDelay içinde yanıt gelmezse sistem çözücüsü de sorulur; ilk
// kullanılabilir yanıt kazanır. DoH'u sessizce engelleyen ağlarda (okul,
// yurt, iş yeri) her bağlantı böylece uzun süre beklemez. Sistem
// çözücüsünden gelen engel sayfası adresleri atılır.
func (r *Resolver) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	type answer struct {
		ips []netip.Addr
		err error
	}
	dohCh := make(chan answer, 1)
	go func() {
		ips, err := r.lookupDoH(ctx, host)
		// Sistem çözücüsü önce yanıt verse de DoH'un durumu kaydedilir.
		r.mu.Lock()
		if err == nil {
			r.dohDown = time.Time{}
		} else if ctx.Err() == nil {
			r.dohDown = time.Now().Add(dohDownFor)
		}
		r.mu.Unlock()
		dohCh <- answer{ips, err}
	}()
	var sysCh chan answer
	startSystem := func() {
		sysCh = make(chan answer, 1)
		go func() {
			ips, err := r.system(ctx, host)
			out := ips[:0:0]
			for _, ip := range ips {
				ip = ip.Unmap()
				if !IsBlockPage(ip.String()) {
					out = append(out, ip)
				}
			}
			sysCh <- answer{out, err}
		}()
	}
	delay := systemDelay
	r.mu.Lock()
	if time.Now().Before(r.dohDown) {
		delay = 0
	}
	r.mu.Unlock()
	wait := time.NewTimer(delay)
	defer wait.Stop()

	var dohErr, sysErr error
	dohDone, sysDone := false, false
	for !(dohDone && sysDone) {
		select {
		case a := <-dohCh:
			dohDone = true
			if len(a.ips) > 0 {
				return a.ips, nil
			}
			dohErr = a.err
			if sysCh == nil {
				startSystem()
			}
		case <-wait.C:
			if sysCh == nil {
				startSystem()
			}
		case a := <-sysCh:
			sysDone = true
			sysCh = nil
			if len(a.ips) > 0 {
				return a.ips, nil
			}
			sysErr = a.err
			if !dohDone {
				// DoH'u beklemeye devam et; sistem yeniden başlatılmasın.
				sysCh = make(chan answer)
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if dohErr != nil {
		return nil, dohErr
	}
	if sysErr != nil {
		return nil, sysErr
	}
	return nil, fmt.Errorf("dns: %s bulunamadı", host)
}

// lookupDoH, adı DoH ile çözer: önce A, A kaydı yoksa AAAA. A sorgusu hata
// verirse AAAA için ayrıca beklenmez.
func (r *Resolver) lookupDoH(ctx context.Context, host string) ([]netip.Addr, error) {
	ips, err := r.lookupType(ctx, host, dnsmessage.TypeA)
	if len(ips) > 0 || err != nil {
		return ips, err
	}
	return r.lookupType(ctx, host, dnsmessage.TypeAAAA)
}

func (r *Resolver) lookupType(ctx context.Context, host string, typ dnsmessage.Type) ([]netip.Addr, error) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(host, ".") + ".")
	if err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{RecursionDesired: true})
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(dnsmessage.Question{Name: name, Type: typ, Class: dnsmessage.ClassINET}); err != nil {
		return nil, err
	}
	query, err := b.Finish()
	if err != nil {
		return nil, err
	}
	msg, err := r.Exchange(ctx, query)
	if err != nil {
		return nil, err
	}
	var p dnsmessage.Parser
	if _, err := p.Start(msg); err != nil {
		return nil, err
	}
	if err := p.SkipAllQuestions(); err != nil {
		return nil, err
	}
	var ips []netip.Addr
	for {
		h, err := p.AnswerHeader()
		if err != nil {
			break
		}
		switch h.Type {
		case dnsmessage.TypeA:
			a, err := p.AResource()
			if err != nil {
				return ips, nil
			}
			ips = append(ips, netip.AddrFrom4(a.A))
		case dnsmessage.TypeAAAA:
			a, err := p.AAAAResource()
			if err != nil {
				return ips, nil
			}
			ips = append(ips, netip.AddrFrom16(a.AAAA))
		default:
			if err := p.SkipAnswer(); err != nil {
				return ips, nil
			}
		}
	}
	return ips, nil
}

// questionKey, sorgunun önbellek anahtarını ve kimliğini çıkarır.
func questionKey(query []byte) (key string, id [2]byte, err error) {
	if len(query) < 12 {
		return "", id, errors.New("dns: kısa sorgu")
	}
	id[0], id[1] = query[0], query[1]
	var p dnsmessage.Parser
	if _, err := p.Start(query); err != nil {
		return "", id, err
	}
	q, err := p.Question()
	if err != nil {
		return "", id, err
	}
	return fmt.Sprintf("%s/%d/%d", strings.ToLower(q.Name.String()), q.Type, q.Class), id, nil
}

// responseTTL, yanıtın ne kadar süre saklanabileceğini hesaplar.
func responseTTL(msg []byte) time.Duration {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || h.Truncated {
		return 0
	}
	if h.RCode != dnsmessage.RCodeSuccess {
		if h.RCode == dnsmessage.RCodeNameError {
			return 30 * time.Second
		}
		return 0
	}
	if err := p.SkipAllQuestions(); err != nil {
		return 0
	}
	min := uint32(3600)
	n := 0
	for {
		ah, err := p.AnswerHeader()
		if err != nil {
			break
		}
		if ah.TTL < min {
			min = ah.TTL
		}
		n++
		if err := p.SkipAnswer(); err != nil {
			break
		}
	}
	if n == 0 {
		return 30 * time.Second
	}
	if min < 30 {
		min = 30
	}
	return time.Duration(min) * time.Second
}
