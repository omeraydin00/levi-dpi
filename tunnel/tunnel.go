// Package tunnel, bir TUN aygıtından gelen IP paketlerini kullanıcı
// alanında TCP/UDP akışlarına çevirir ve motora verir. Telefonlardaki VPN
// kipinin altyapısıdır.
package tunnel

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	tcore "github.com/xjasonlyu/tun2socks/v2/core"
	"github.com/xjasonlyu/tun2socks/v2/core/adapter"
	"github.com/xjasonlyu/tun2socks/v2/core/device/fdbased"
	"github.com/xjasonlyu/tun2socks/v2/core/device/iobased"
	"golang.org/x/net/dns/dnsmessage"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"

	"levi-dpi/core"
)

const (
	dnsPort        = 53
	quicPort       = 443
	udpIdleTimeout = 90 * time.Second
	dnsTimeout     = 10 * time.Second
	connectTimeout = 8 * time.Second
	v6CheckEvery   = 20 * time.Second
	// Aynı anda kurulmakta olan en çok TCP bağlantısı.
	maxInFlight = 2048
)

// Tunnel, açık bir tüneldir.
type Tunnel struct {
	engine   *core.Engine
	stack    *stack.Stack
	closeDev func()
	once     sync.Once

	v6OK atomic.Bool
	v6At atomic.Int64
}

// Open, verilen TUN dosya tanıtıcısı üzerinde tüneli başlatır. headerLen,
// her paketin başındaki ek başlığın uzunluğudur: Android'de 0, Apple utun
// aygıtlarında 4. Tanıtıcının sahipliği tünele geçer.
func Open(fd, mtu, headerLen int, engine *core.Engine) (*Tunnel, error) {
	var (
		ep       stack.LinkEndpoint
		closeDev func()
	)
	switch headerLen {
	case 0:
		dev, err := fdbased.Open(strconv.Itoa(fd), uint32(mtu), 0)
		if err != nil {
			return nil, err
		}
		ep, closeDev = dev, dev.Close
	case utunHeaderLen:
		u := newUTUN(fd)
		io, err := iobased.New(u, uint32(mtu), 0)
		if err != nil {
			u.Close()
			return nil, err
		}
		ep, closeDev = io, func() { u.Close() }
	default:
		return nil, fmt.Errorf("desteklenmeyen paket başlığı uzunluğu: %d", headerLen)
	}
	t := &Tunnel{engine: engine, closeDev: closeDev}
	s, err := tcore.CreateStack(&tcore.Config{
		LinkEndpoint:     ep,
		TransportHandler: t,
	})
	if err != nil {
		closeDev()
		return nil, err
	}
	// UDP'yi kendi işleyicimize al: QUIC'i geri çevirebilmek için isteği
	// uç nokta oluşturulmadan önce görmek gerekiyor.
	f := udp.NewForwarder(s, t.udpRequest)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, f.HandlePacket)
	// TCP'yi de: uygulamanın bağlantısı ancak hedefe ulaşılabildiyse
	// kabul edilmeli (bkz. tcpRequest).
	tf := tcp.NewForwarder(s, 0, maxInFlight, t.tcpRequest)
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tf.HandlePacket)
	t.stack = s
	return t, nil
}

// Close, tüneli kapatır.
func (t *Tunnel) Close() {
	t.once.Do(func() {
		// Önce arayüzü yığından ayır: paket okuyan iş parçacığı ancak
		// böyle uyanır. Yoksa tanıtıcı kapansa bile okuma sürdüğü için
		// çekirdek TUN aygıtını bir sonraki pakete kadar yaşatır.
		for id := range t.stack.NICInfo() {
			t.stack.RemoveNIC(id)
		}
		t.closeDev()
		t.stack.Close()
	})
}

func addrOf(a tcpip.Address) netip.Addr {
	ip, _ := netip.AddrFromSlice(a.AsSlice())
	return ip.Unmap()
}

// HandleTCP ve HandleUDP kullanılmaz; istekler tcpRequest ve udpRequest'e
// gelir. Yığını kuran kitaplık bir işleyici istediği için duruyorlar.
func (t *Tunnel) HandleTCP(c adapter.TCPConn) { c.Close() }
func (t *Tunnel) HandleUDP(c adapter.UDPConn) { c.Close() }

// tcpRequest, uygulamanın açmak istediği her TCP bağlantısı için çağrılır
// (her istek kendi iş parçacığında gelir).
//
// Önce hedefe bağlanılır, uygulamanın bağlantısı ancak ondan sonra kabul
// edilir. Sıra önemli: hedefe ulaşılamıyorsa (ör. ağda IPv6 yokken IPv6
// adresi) uygulama RST alır ve hemen diğer adrese döner. Tersi yapılıp
// bağlantı önce kabul edilirse uygulama "bağlandım" sanır, başka adres
// denemez ve bağlantı kapandı hatası verir.
func (t *Tunnel) tcpRequest(r *tcp.ForwarderRequest) {
	id := r.ID()
	host := addrOf(id.LocalAddress).String()
	port := int(id.LocalPort)

	accept := func() net.Conn {
		var wq waiter.Queue
		ep, err := r.CreateEndpoint(&wq)
		if err != nil {
			r.Complete(true)
			return nil
		}
		r.Complete(false)
		keepAlive(ep)
		return gonet.NewTCPConn(&wq, ep)
	}

	if port == dnsPort {
		if c := accept(); c != nil {
			t.dnsTCP(c)
		}
		return
	}
	if core.IsBlockPage(host) {
		// Asıl hedef ilk veriden öğrenilecek; önce kabul etmek gerekiyor.
		if c := accept(); c != nil {
			t.engine.HandleTCP(c, host, port)
		}
		return
	}

	redial := func(ctx context.Context) (net.Conn, error) {
		return t.engine.DialHost(ctx, host, port)
	}
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	up, err := redial(ctx)
	cancel()
	if err != nil {
		r.Complete(true)
		return
	}
	c := accept()
	if c == nil {
		up.Close()
		return
	}
	t.engine.Relay(c, up, redial, host)
}

// keepAlive, kopmuş bağlantıların fark edilmesi için TCP canlı tutmayı açar.
func keepAlive(ep tcpip.Endpoint) {
	ep.SocketOptions().SetKeepAlive(true)
	idle := tcpip.KeepaliveIdleOption(60 * time.Second)
	ep.SetSockOpt(&idle)
	interval := tcpip.KeepaliveIntervalOption(30 * time.Second)
	ep.SetSockOpt(&interval)
	ep.SetSockOptInt(tcpip.KeepaliveCountOption, 9)
}

func (t *Tunnel) udpRequest(r *udp.ForwarderRequest) bool {
	id := r.ID()
	// QUIC (HTTP/3) geri çevrilir: uygulama hemen TCP'ye döner ve
	// bağlantı motordan geçer.
	if id.LocalPort == quicPort {
		return false
	}
	var wq waiter.Queue
	ep, err := r.CreateEndpoint(&wq)
	if err != nil {
		return false
	}
	conn := gonet.NewUDPConn(&wq, ep)
	dst := netip.AddrPortFrom(addrOf(id.LocalAddress), id.LocalPort)
	if id.LocalPort == dnsPort {
		go t.dnsUDP(conn)
	} else {
		go t.relayUDP(conn, dst)
	}
	return true
}

// dnsUDP, uygulamanın DNS sorgularını motorun çözücüsüyle yanıtlar.
func (t *Tunnel) dnsUDP(c *gonet.UDPConn) {
	defer c.Close()
	buf := make([]byte, 4096)
	var wg sync.WaitGroup
	for {
		c.SetReadDeadline(time.Now().Add(dnsTimeout))
		n, err := c.Read(buf)
		if err != nil {
			break
		}
		query := append([]byte(nil), buf[:n]...)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if resp, err := t.resolve(query); err == nil {
				c.Write(resp)
			}
		}()
	}
	wg.Wait()
}

// resolve, bir DNS sorgusunu yanıtlar. Ağda IPv6 yokken AAAA sorgularına
// boş yanıt verir: uygulamalar hiç ulaşamayacakları adresleri denemez.
func (t *Tunnel) resolve(query []byte) ([]byte, error) {
	if isAAAA(query) && !t.hasIPv6() {
		return emptyAnswer(query), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), dnsTimeout)
	defer cancel()
	return t.engine.Resolver.Exchange(ctx, query)
}

// hasIPv6, asıl ağın IPv6 ile dışarı çıkıp çıkamadığını söyler. Ağ
// değişebildiği için sonuç kısa süre saklanır.
func (t *Tunnel) hasIPv6() bool {
	now := time.Now().UnixNano()
	if at := t.v6At.Load(); at != 0 && now-at < int64(v6CheckEvery) {
		return t.v6OK.Load()
	}
	// UDP'de bağlanmak paket yollamaz; yalnızca yönlendirme tablosunda
	// bu adrese yol olup olmadığına bakar.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	c, err := t.engine.Dial(ctx, "udp", "[2001:4860:4860::8888]:53")
	cancel()
	if err == nil {
		c.Close()
	}
	t.v6OK.Store(err == nil)
	t.v6At.Store(now)
	return err == nil
}

// isAAAA, sorgunun IPv6 adresi (AAAA) isteyip istemediğine bakar.
func isAAAA(query []byte) bool {
	var p dnsmessage.Parser
	if _, err := p.Start(query); err != nil {
		return false
	}
	q, err := p.Question()
	return err == nil && q.Type == dnsmessage.TypeAAAA
}

// emptyAnswer, sorguya "böyle bir kayıt yok" anlamına gelen boş yanıtı
// üretir: başlıktaki bayraklar dışında sorgunun kendisidir.
func emptyAnswer(query []byte) []byte {
	resp := append([]byte(nil), query...)
	resp[2] |= 0x80 // QR: yanıt
	resp[3] = 0x80  // RA açık, hata kodu 0
	return resp
}

// dnsTCP, TCP üzerinden gelen DNS sorgularını yanıtlar.
func (t *Tunnel) dnsTCP(c net.Conn) {
	defer c.Close()
	var l [2]byte
	for {
		c.SetReadDeadline(time.Now().Add(dnsTimeout))
		if _, err := io.ReadFull(c, l[:]); err != nil {
			return
		}
		query := make([]byte, binary.BigEndian.Uint16(l[:]))
		if _, err := io.ReadFull(c, query); err != nil {
			return
		}
		resp, err := t.resolve(query)
		if err != nil {
			return
		}
		out := binary.BigEndian.AppendUint16(make([]byte, 0, len(resp)+2), uint16(len(resp)))
		if _, err := c.Write(append(out, resp...)); err != nil {
			return
		}
	}
}

// relayUDP, bir UDP akışını (sesli sohbet, oyun...) değiştirmeden taşır.
func (t *Tunnel) relayUDP(c *gonet.UDPConn, dst netip.AddrPort) {
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	up, err := t.engine.Dial(ctx, "udp", dst.String())
	cancel()
	if err != nil {
		return
	}
	defer up.Close()

	var stopped atomic.Bool
	// Süre iki yön için ortaktır: tek yönlü akan bir akış, diğer yön
	// sessiz diye kapanmaz.
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 65535)
		for {
			src.SetReadDeadline(time.Now().Add(udpIdleTimeout))
			n, err := src.Read(buf)
			if err != nil {
				idle := time.Since(time.Unix(0, last.Load()))
				if ne, ok := err.(net.Error); ok && ne.Timeout() && idle < udpIdleTimeout && !stopped.Load() {
					continue
				}
				return
			}
			last.Store(time.Now().UnixNano())
			if _, err := dst.Write(buf[:n]); err != nil {
				return
			}
		}
	}
	go cp(up, c)
	go cp(c, up)
	<-done
	// Bir yön durdu; diğerini de uyandır.
	stopped.Store(true)
	c.SetReadDeadline(time.Now())
	up.SetReadDeadline(time.Now())
	<-done
}
