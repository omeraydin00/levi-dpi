package divert

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"sync"
	"time"
)

// rstWindow, ClientHello'dan sonra bu süre içinde gelen bağlantı kesme
// (RST) paketinin engel sayıldığı süredir. Türk Telekom'da engel RST'si
// birkaç on milisaniyede gelir.
const rstWindow = 3 * time.Second

// stallSends, aynı ClientHello'nun kaçıncı gönderilişinde bağlantının
// sessizce engellendiğine karar verildiğidir. Bazı hatlarda sağlayıcı RST
// yollamaz, paketleri yutar; Windows da aynı paketi yaklaşık 0,6 saniye
// içinde iki kez yeniden gönderir.
const stallSends = 3

type helloKey struct {
	remote netip.Addr
	port   uint16 // uygulamanın yerel portu
}

type helloSeen struct {
	at    time.Time
	name  string
	seq   uint32 // ClientHello'nun TCP sıra numarası
	sends int    // aynı paketin kaç kez gönderildiği
}

// learner, motora çevrilmeyen bağlantılarda ClientHello'yu, hemen ardından
// gelen RST'yi ve yanıtsız kalıp yeniden gönderilen ClientHello'ları izler.
// Böylece DNS'i engellenmemiş ama bağlantısı kesilen ya da sessizce yutulan
// siteler de bulunur.
type learner struct {
	mu     sync.Mutex
	hellos map[helloKey]helloSeen
	now    func() time.Time
}

func newLearner() *learner {
	return &learner{hellos: make(map[helloKey]helloSeen), now: time.Now}
}

// hello, uygulamadan çıkan bir ClientHello görüldüğünde çağrılır. Aynı paket
// yanıt alamadan stallSends kez gönderildiyse stalled=true ve (biliniyorsa)
// sitenin adı döner.
func (l *learner) hello(remote netip.Addr, port uint16, seq uint32, data []byte) (name string, stalled bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.hellos) > 4096 {
		for k, h := range l.hellos {
			if now.Sub(h.at) > rstWindow {
				delete(l.hellos, k)
			}
		}
	}
	k := helloKey{remote.Unmap(), port}
	h, ok := l.hellos[k]
	if !ok || h.seq != seq {
		h = helloSeen{name: sniFromPrefix(data), seq: seq}
	}
	h.at = now
	// Geniş filtrede ClientHello olmayan veri de gelir; onlar sayılmaz.
	if len(data) > 5 && data[0] == 0x16 && data[5] == 0x01 {
		h.sends++
	}
	if h.sends >= stallSends {
		delete(l.hellos, k)
		return h.name, true
	}
	l.hellos[k] = h
	return "", false
}

// rst, bir RST geldiğinde çağrılır. Aynı bağlantıda kısa süre önce
// ClientHello görüldüyse blocked=true ve (biliniyorsa) sitenin adı döner.
func (l *learner) rst(remote netip.Addr, port uint16) (name string, blocked bool) {
	k := helloKey{remote.Unmap(), port}
	l.mu.Lock()
	defer l.mu.Unlock()
	h, ok := l.hellos[k]
	if !ok {
		return "", false
	}
	delete(l.hellos, k)
	if l.now().Sub(h.at) > rstWindow {
		return "", false
	}
	return h.name, true
}

// sniFromPrefix, ClientHello'nun eldeki kısmından sunucu adını çıkarır.
// ClientHello birden çok pakete yayılabilir; ad ilk pakette değilse boş
// döner.
func sniFromPrefix(b []byte) string {
	if len(b) < 9 || b[0] != 0x16 || b[1] != 0x03 || b[5] != 0x01 {
		return ""
	}
	i := 9 + 34 // kayıt(5) + handshake başlığı(4) + sürüm ve random(34)
	if i >= len(b) {
		return ""
	}
	i += 1 + int(b[i]) // session id
	if i+2 > len(b) {
		return ""
	}
	i += 2 + int(binary.BigEndian.Uint16(b[i:])) // cipher suites
	if i+1 > len(b) {
		return ""
	}
	i += 1 + int(b[i]) // compression
	if i+2 > len(b) {
		return ""
	}
	i += 2 // eklentilerin toplam uzunluğu
	for i+4 <= len(b) {
		typ := binary.BigEndian.Uint16(b[i:])
		l := int(binary.BigEndian.Uint16(b[i+2:]))
		i += 4
		if typ == 0 {
			// liste uzunluğu(2) + ad tipi(1) + ad uzunluğu(2) + ad
			if i+5 > len(b) || b[i+2] != 0 {
				return ""
			}
			n := int(binary.BigEndian.Uint16(b[i+3:]))
			if n == 0 || i+5+n > len(b) {
				return ""
			}
			return string(b[i+5 : i+5+n])
		}
		i += l
	}
	return ""
}

// sniffFilter, öğrenme için kopyası alınan paketlerdir: motora çevrilmeyen
// bağlantılardaki ClientHello'lar ve 443'ten gelen RST'ler.
func sniffFilter(payloadMatch bool) string {
	hello := "tcp.PayloadLength > 5"
	if payloadMatch {
		hello += " and tcp.Payload[0] == 22 and tcp.Payload[5] == 1"
	}
	return fmt.Sprintf("(outbound and !loopback and tcp and tcp.DstPort == %d and %s"+
		" and ((ip and ip.TTL != %d) or (ipv6 and ipv6.HopLimit != %d)))"+
		" or (inbound and !loopback and tcp and tcp.SrcPort == %d and tcp.Rst)",
		httpsPort, hello, markTTL, markTTL, httpsPort)
}

// dnsFilter, sağlayıcıdan gelen DNS yanıtlarıdır.
const dnsFilter = "inbound and !loopback and udp and udp.SrcPort == 53"
