package divert

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

// markTTL, levi-dpi'nin kendi açtığı bağlantıların TTL değeridir. WinDivert
// filtreleri bu değeri taşıyan paketleri yakalamaz; böylece motorun dışarı
// açtığı bağlantılar yeniden motora dönmez. Windows'ta varsayılan 128'dir.
const markTTL = 117

// httpsPort, yönlendirilen tek porttur.
const httpsPort = 443

// maxRedirect, filtreye yazılan en fazla adres sayısıdır. WinDivert
// filtresinin uzunluğu sınırlıdır.
const maxRedirect = 120

// ipSet, bağlantıları motora çevrilecek IPv4 adresleridir. Sabit adresler
// (engel sayfası) hiç düşmez; diğerleri en eski kullanılandan atılır.
type ipSet struct {
	mu    sync.Mutex
	ips   map[netip.Addr]time.Time
	fixed map[netip.Addr]bool
	max   int
	now   func() time.Time
}

func newIPSet(max int, fixed ...netip.Addr) *ipSet {
	s := &ipSet{
		ips:   make(map[netip.Addr]time.Time),
		fixed: make(map[netip.Addr]bool),
		max:   max,
		now:   time.Now,
	}
	for _, ip := range fixed {
		if ip.Is4() {
			s.fixed[ip] = true
		}
	}
	return s
}

// add, adresleri ekler. Listede yeni bir adres olduysa true döner.
func (s *ipSet) add(ips ...netip.Addr) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	now := s.now()
	for _, ip := range ips {
		ip = ip.Unmap()
		if !ip.Is4() || s.fixed[ip] {
			continue
		}
		if _, ok := s.ips[ip]; !ok {
			changed = true
		}
		s.ips[ip] = now
	}
	for len(s.ips)+len(s.fixed) > s.max {
		var oldest netip.Addr
		var t time.Time
		for ip, at := range s.ips {
			if !oldest.IsValid() || at.Before(t) {
				oldest, t = ip, at
			}
		}
		delete(s.ips, oldest)
		changed = true
	}
	return changed
}

func (s *ipSet) has(ip netip.Addr) bool {
	ip = ip.Unmap()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fixed[ip] {
		return true
	}
	_, ok := s.ips[ip]
	return ok
}

func (s *ipSet) list() []netip.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]netip.Addr, 0, len(s.ips)+len(s.fixed))
	for ip := range s.fixed {
		out = append(out, ip)
	}
	for ip := range s.ips {
		out = append(out, ip)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Less(out[j]) })
	return out
}

// flowKey, motora çevrilmiş bir uygulama bağlantısıdır: uygulamanın yerel
// adresi ve portu ile gitmek istediği sunucu.
type flowKey struct {
	local  netip.Addr
	port   uint16
	remote netip.Addr
}

type flowState struct {
	seen   time.Time
	closed bool
}

// flowTable, motora çevrilen bağlantıları tutar. Yalnızca SYN ile başlayan
// bağlantılar çevrilir; adres listeye eklenmeden önce açılmış bağlantılar
// olduğu gibi akmaya devam eder.
type flowTable struct {
	mu  sync.Mutex
	m   map[flowKey]*flowState
	now func() time.Time
}

func newFlowTable() *flowTable {
	return &flowTable{m: make(map[flowKey]*flowState), now: time.Now}
}

func (t *flowTable) open(k flowKey) {
	t.mu.Lock()
	t.m[k] = &flowState{seen: t.now()}
	t.mu.Unlock()
}

// touch, bağlantı tablodaysa son görülme zamanını günceller ve true döner.
func (t *flowTable) touch(k flowKey, closing bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	f, ok := t.m[k]
	if !ok {
		return false
	}
	f.seen = t.now()
	if closing {
		f.closed = true
	}
	return true
}

func (t *flowTable) has(k flowKey) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.m[k]
	return ok
}

// sweep, kapanmış ya da uzun süredir sessiz bağlantıları siler.
func (t *flowTable) sweep() {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for k, f := range t.m {
		idle := now.Sub(f.seen)
		if (f.closed && idle > time.Minute) || idle > 30*time.Minute {
			delete(t.m, k)
		}
	}
}

func (t *flowTable) len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.m)
}

// action, yönlendirme kararının ne olduğunu söyler.
type action int

const (
	actPass    action = iota // olduğu gibi geçir
	actDrop                  // at
	actToProxy               // motora çevrildi; gelen paket olarak gönder
	actToApp                 // motordan uygulamaya; gelen paket olarak gönder
)

// redirector, uygulama ile motor arasındaki paketleri yansıtır. WinDivert'in
// streamdump örneğindeki yöntemdir: uygulamanın sunucuya giden paketinde
// adresler yer değiştirir ve hedef port motorun portu olur. Motor bağlantıyı
// sunucudan geliyormuş gibi görür; uzak adresi, gidilmek istenen sunucudur.
type redirector struct {
	set       *ipSet
	flows     *flowTable
	proxyPort uint16
}

// process, paketi yerinde değiştirir ve ne yapılacağını döner.
func (r *redirector) process(b []byte) action {
	p, ok := parse(b)
	if !ok || p.v6 {
		return actPass
	}
	if p.proto == protoUDP {
		// Engelli adreslere QUIC'i kapat; uygulama TCP'ye düşer.
		if p.dstPort() == httpsPort && r.set.has(p.dstIP()) {
			return actDrop
		}
		return actPass
	}
	flags := p.tcpFlags()
	closing := flags&(tcpFIN|tcpRST) != 0
	switch {
	case p.srcPort() == r.proxyPort:
		// Motordan uygulamaya: yerel:motor -> sunucu:uygulamaPortu
		k := flowKey{local: p.srcIP(), port: p.dstPort(), remote: p.dstIP()}
		if !r.flows.touch(k, closing) {
			return actPass
		}
		p.swapIPs()
		p.setSrcPort(httpsPort)
		return actToApp
	case p.dstPort() == httpsPort:
		// Uygulamadan sunucuya: yerel:uygulamaPortu -> sunucu:443
		k := flowKey{local: p.srcIP(), port: p.srcPort(), remote: p.dstIP()}
		if flags&tcpSYN != 0 && flags&tcpACK == 0 && r.set.has(k.remote) {
			r.flows.open(k)
		} else if !r.flows.touch(k, closing) {
			return actPass
		}
		p.swapIPs()
		p.setDstPort(r.proxyPort)
		return actToProxy
	}
	return actPass
}

// redirectFilter, yönlendirme için WinDivert filtresini kurar. Motorun
// kendi bağlantıları (TTL markTTL) ve TTL'i 1 olan paketler (motorun "ters"
// yöntemi) yakalanmaz.
func redirectFilter(ips []netip.Addr, proxyPort uint16) string {
	ret := fmt.Sprintf("(outbound and tcp and tcp.SrcPort == %d)", proxyPort)
	var addrs []string
	for _, ip := range ips {
		if ip.Is4() {
			addrs = append(addrs, "ip.DstAddr == "+ip.String())
		}
	}
	if len(addrs) == 0 {
		return ret
	}
	fwd := fmt.Sprintf("(outbound and !loopback and ip and ip.TTL != %d and ip.TTL > 1 and "+
		"((tcp and tcp.DstPort == %d) or (udp and udp.DstPort == %d)) and (%s))",
		markTTL, httpsPort, httpsPort, strings.Join(addrs, " or "))
	return fwd + " or " + ret
}
