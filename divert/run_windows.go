//go:build windows

package divert

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"levi-dpi/core"
)

// Öncelikler: yönlendirme en önce görür.
const (
	prioRedirect = 1000
	prioDNS      = 900
	prioSniff    = 800
)

// Runner, çalışan derin kiptir.
type Runner struct {
	engine *core.Engine
	logf   func(format string, args ...any)
	w      *winDivert

	set   *ipSet
	names *nameSet
	learn *learner
	r     *redirector
	ln    net.Listener

	mu     sync.Mutex
	redir  *handle
	others []*handle
	closed bool
	done   chan struct{}
	wg     sync.WaitGroup
}

// Start, derin kipi başlatır. Motor, Dial ile kurulmuş olmalıdır; yoksa
// motorun kendi bağlantıları da yakalanır.
func Start(engine *core.Engine, logf func(format string, args ...any)) (*Runner, error) {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if !IsAdmin() {
		return nil, errors.New("yönetici izni gerekiyor")
	}
	dir, err := install()
	if err != nil {
		return nil, fmt.Errorf("sürücü kurulamadı: %w", err)
	}
	w, err := loadDLL(dir)
	if err != nil {
		return nil, err
	}

	var fixed []netip.Addr
	for _, s := range core.BlockPages() {
		if ip, err := netip.ParseAddr(s); err == nil {
			fixed = append(fixed, ip)
		}
	}
	r := &Runner{
		engine: engine,
		logf:   logf,
		w:      w,
		set:    newIPSet(maxRedirect, fixed...),
		names:  newNameSet(),
		learn:  newLearner(),
		done:   make(chan struct{}),
	}

	// Yansıtılan bağlantılar bu dinleyiciye gelir.
	for port := 1924; port < 1940 && r.ln == nil; port++ {
		r.ln, err = net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
	}
	if r.ln == nil {
		return nil, fmt.Errorf("dinleyici açılamadı: %w", err)
	}
	port := r.ln.Addr().(*net.TCPAddr).Port
	r.r = &redirector{set: r.set, flows: newFlowTable(), proxyPort: uint16(port)}
	if err := allowInbound(port); err != nil {
		logf("güvenlik duvarı izni eklenemedi: %v", err)
	}

	if err := r.openRedirect(); err != nil {
		r.ln.Close()
		return nil, err
	}
	dnsH, err := w.openHandle(dnsFilter, prioDNS, 0)
	if err != nil {
		r.Stop()
		return nil, fmt.Errorf("DNS yakalanamadı: %w", err)
	}
	r.addOther(dnsH)
	r.wg.Add(1)
	go r.dnsLoop(dnsH)

	sniffH, err := w.openHandle(sniffFilter(true), prioSniff, flagSniff|flagRecvOnly)
	if err != nil {
		// Eski bir sürücü veri eşleştirmeyi bilmiyorsa daha geniş filtre.
		sniffH, err = w.openHandle(sniffFilter(false), prioSniff, flagSniff|flagRecvOnly)
	}
	if err != nil {
		logf("öğrenme kapalı: %v", err)
	} else {
		r.addOther(sniffH)
		r.wg.Add(1)
		go r.sniffLoop(sniffH)
	}

	r.wg.Add(2)
	go r.acceptLoop()
	go r.sweepLoop()
	flushDNS()
	logf("derin kip açık: engelli sitelere giden bağlantılar levi-dpi'den geçiyor (port %d)", port)
	return r, nil
}

func (r *Runner) addOther(h *handle) {
	r.mu.Lock()
	r.others = append(r.others, h)
	r.mu.Unlock()
}

// openRedirect, güncel adres listesiyle yeni bir yönlendirme tutamacı açar
// ve eskisini, kuyruğundakileri işledikten sonra kapatır. Arada boşluk
// kalmaz: yeni tutamaç eskisi kapanmadan açılır.
func (r *Runner) openRedirect() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	h, err := r.w.openHandle(redirectFilter(r.set.list(), r.r.proxyPort), prioRedirect, 0)
	if err != nil {
		return fmt.Errorf("yönlendirme açılamadı: %w", err)
	}
	old := r.redir
	r.redir = h
	r.wg.Add(1)
	go r.redirectLoop(h)
	if old != nil {
		old.stopRecv()
	}
	return nil
}

// addBlocked, adresleri yönlendirme listesine ekler; liste değiştiyse
// filtreyi yeniler.
func (r *Runner) addBlocked(ips ...netip.Addr) {
	if r.set.add(ips...) {
		if err := r.openRedirect(); err != nil {
			r.logf("%v", err)
		}
	}
}

func (r *Runner) redirectLoop(h *handle) {
	defer r.wg.Done()
	defer h.closeHandle()
	buf := make([]byte, 0xffff+40)
	for {
		var addr address
		n, err := h.recvPacket(buf, &addr)
		if err != nil {
			return
		}
		pkt := buf[:n]
		switch r.r.process(pkt) {
		case actDrop:
			continue
		case actToProxy, actToApp:
			addr.setOutbound(false)
		}
		h.sendPacket(pkt, &addr)
	}
}

func (r *Runner) dnsLoop(h *handle) {
	defer r.wg.Done()
	// Tutamaç, yoldaki yanıtlar gönderildikten sonra kapanır.
	var inflight sync.WaitGroup
	defer h.closeHandle()
	defer inflight.Wait()
	buf := make([]byte, 0xffff+40)
	for {
		var addr address
		n, err := h.recvPacket(buf, &addr)
		if err != nil {
			return
		}
		pkt := append([]byte(nil), buf[:n]...)
		inflight.Add(1)
		go func() {
			defer inflight.Done()
			r.fixDNS(h, pkt, addr)
		}()
	}
}

// fixDNS, sağlayıcının yanıtına bakar. Engel sayfası döndüyse ya da ad
// engelli olarak biliniyorsa yanıtı DoH ile alınan doğrusuyla değiştirir,
// IPv4 adreslerini yönlendirme listesine ekler. Diğer yanıtlar olduğu
// gibi geçer.
func (r *Runner) fixDNS(h *handle, pkt []byte, addr address) {
	out := pkt
	defer func() { h.sendPacket(out, &addr) }()

	p, ok := parse(pkt)
	if !ok || p.proto != protoUDP {
		return
	}
	resp := p.payload()
	name, _, ok := dnsQuestion(resp)
	if !ok {
		return
	}
	poisoned := hasBlockPage(resp)
	if !poisoned && !r.names.has(name) {
		return
	}
	if poisoned {
		r.engine.MarkBlocked(name)
		if r.names.add(name) {
			r.logf("%s engelli (DNS), uygulamalar için yönlendiriliyor", core.SiteKey(name))
		}
	}
	q, err := queryFor(resp)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	fresh, err := r.engine.Resolver.Exchange(ctx, q)
	cancel()
	if err != nil {
		// Engel sayfası adresi de yönlendirildiği için motor bağlantının
		// asıl adını ClientHello'dan bulur.
		return
	}
	fixed, ips, err := keepV4(fresh)
	if err != nil {
		return
	}
	r.addBlocked(ips...)
	out = p.withUDPPayload(fixed)
}

func (r *Runner) sniffLoop(h *handle) {
	defer r.wg.Done()
	defer h.closeHandle()
	buf := make([]byte, 0xffff+40)
	for {
		var addr address
		n, err := h.recvPacket(buf, &addr)
		if err != nil {
			return
		}
		p, ok := parse(buf[:n])
		if !ok || p.proto != protoTCP {
			continue
		}
		if addr.outbound() {
			// Çevrilen bağlantılar buraya gelmez. Adres listeye girmeden
			// açılmış bağlantılar gelir; onlar da takılabilir.
			name, stalled := r.learn.hello(p.dstIP(), p.srcPort(), p.tcpSeq(), p.payload())
			if stalled {
				r.block(name, p.dstIP(), "yanıtsız kaldı")
				// Uygulama zaman aşımını beklemeden yeniden bağlansın; yeni
				// bağlantı motora çevrilir.
				r.resetApp(p, addr)
			}
			continue
		}
		remote := p.srcIP()
		if r.set.has(remote) {
			continue
		}
		name, blocked := r.learn.rst(remote, p.dstPort())
		if !blocked {
			continue
		}
		r.block(name, remote, "kesildi")
	}
}

// block, engelli olduğu anlaşılan siteyi ve adresini yönlendirmeye alır.
func (r *Runner) block(name string, remote netip.Addr, why string) {
	site := remote.String()
	if name != "" {
		site = core.SiteKey(name)
		r.engine.MarkBlocked(name)
		if r.names.add(name) {
			// Önbellekteki IPv6 yanıtları da atılsın; uygulama IPv4'e
			// dönsün.
			flushDNS()
		}
	}
	if r.set.has(remote) {
		return
	}
	r.logf("%s bağlantısı %s, uygulamalar için yönlendiriliyor", site, why)
	r.addBlocked(remote)
	if name != "" {
		go r.addSiblings(name)
	}
}

// addSiblings, adın öbür adreslerini de yönlendirmeye alır. Yoksa uygulama
// her yeni adreste bir kez daha takılırdı.
func (r *Runner) addSiblings(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := r.engine.Resolver.LookupIP(ctx, name)
	if err != nil {
		r.logf("%s adresleri alınamadı: %v", name, err)
		return
	}
	r.addBlocked(ips...)
}

// resetApp, uygulamanın takılmış bağlantısını sunucudan RST gelmiş gibi
// kapatır. İzleme tutamacı paket gönderemediği için yönlendirme tutamacı
// kullanılır.
func (r *Runner) resetApp(p packet, addr address) {
	addr.setOutbound(false)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.redir == nil {
		return
	}
	if err := r.redir.sendPacket(p.rstReply(), &addr); err != nil {
		r.logf("takılan bağlantı kapatılamadı: %v", err)
	}
}

func (r *Runner) acceptLoop() {
	defer r.wg.Done()
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		go r.serve(c)
	}
}

// serve, yansıtılmış bir uygulama bağlantısını motora verir. Uzak adres,
// uygulamanın gitmek istediği sunucudur.
func (r *Runner) serve(c net.Conn) {
	ra, _ := c.RemoteAddr().(*net.TCPAddr)
	la, _ := c.LocalAddr().(*net.TCPAddr)
	if ra == nil || la == nil {
		c.Close()
		return
	}
	remote, _ := netip.AddrFromSlice(ra.IP)
	local, _ := netip.AddrFromSlice(la.IP)
	k := flowKey{local: local.Unmap(), port: uint16(ra.Port), remote: remote.Unmap()}
	if !r.r.flows.has(k) {
		c.Close()
		return
	}
	r.engine.HandleTCP(c, k.remote.String(), httpsPort)
}

func (r *Runner) sweepLoop() {
	defer r.wg.Done()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			r.r.flows.sweep()
		case <-r.done:
			return
		}
	}
}

// Sites, derin kipin engelli bulduğu site sayısıdır.
func (r *Runner) Sites() int { return r.names.len() }

// Stop, derin kipi kapatır.
func (r *Runner) Stop() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	redir, others := r.redir, r.others
	r.mu.Unlock()

	close(r.done)
	if r.ln != nil {
		r.ln.Close()
	}
	// Döngüler kuyruktakileri bitirip kendi tutamaçlarını kapatır.
	if redir != nil {
		redir.stopRecv()
	}
	for _, h := range others {
		h.stopRecv()
	}
	r.wg.Wait()
	flushDNS()
}
