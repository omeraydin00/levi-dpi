// Package divert, Windows'ta sistem proxy ayarına uymayan uygulamaların
// (Discord masaüstü uygulaması gibi) engelli sitelere giden bağlantılarını
// WinDivert sürücüsüyle yakalayıp levi-dpi'nin motoruna çevirir. Engelli
// olmayan trafiğe dokunmaz.
//
// Bu dosyadaki paket işleme kısmı platformdan bağımsızdır ve her yerde
// test edilir. Sağlama toplamlarını gönderirken WinDivert yeniden hesaplar.
package divert

import (
	"encoding/binary"
	"net/netip"
)

const (
	protoTCP = 6
	protoUDP = 17

	tcpFIN = 0x01
	tcpSYN = 0x02
	tcpRST = 0x04
	tcpACK = 0x10
)

// packet, IPv4 ya da IPv6 üzerindeki bir TCP veya UDP paketidir. Alanlar
// b'nin içine işaret eder; değişiklikler doğrudan b'ye yazılır.
type packet struct {
	b     []byte
	v6    bool
	proto byte
	l4    int // TCP/UDP başlığının başladığı yer
	data  int // verinin başladığı yer
}

// parse, paketi çözer. IPv6 uzantı başlığı taşıyan ya da TCP/UDP olmayan
// paketlerde ok=false döner; bunlar olduğu gibi geçirilir.
func parse(b []byte) (p packet, ok bool) {
	if len(b) < 20 {
		return p, false
	}
	p.b = b
	switch b[0] >> 4 {
	case 4:
		ihl := int(b[0]&0x0f) * 4
		total := int(binary.BigEndian.Uint16(b[2:4]))
		if ihl < 20 || total < ihl || total > len(b) {
			return p, false
		}
		// Parçalanmış IP paketlerinin ilk parçası dışında başlık yoktur.
		if binary.BigEndian.Uint16(b[6:8])&0x1fff != 0 {
			return p, false
		}
		p.b = b[:total]
		p.proto = b[9]
		p.l4 = ihl
	case 6:
		if len(b) < 40 {
			return p, false
		}
		total := 40 + int(binary.BigEndian.Uint16(b[4:6]))
		if total > len(b) {
			return p, false
		}
		p.b = b[:total]
		p.v6 = true
		p.proto = b[6]
		p.l4 = 40
	default:
		return p, false
	}
	switch p.proto {
	case protoTCP:
		if len(p.b) < p.l4+20 {
			return p, false
		}
		off := int(p.b[p.l4+12]>>4) * 4
		if off < 20 || p.l4+off > len(p.b) {
			return p, false
		}
		p.data = p.l4 + off
	case protoUDP:
		if len(p.b) < p.l4+8 {
			return p, false
		}
		p.data = p.l4 + 8
	default:
		return p, false
	}
	return p, true
}

func (p packet) srcIP() netip.Addr {
	if p.v6 {
		return netip.AddrFrom16([16]byte(p.b[8:24]))
	}
	return netip.AddrFrom4([4]byte(p.b[12:16]))
}

func (p packet) dstIP() netip.Addr {
	if p.v6 {
		return netip.AddrFrom16([16]byte(p.b[24:40]))
	}
	return netip.AddrFrom4([4]byte(p.b[16:20]))
}

func (p packet) srcPort() uint16 { return binary.BigEndian.Uint16(p.b[p.l4:]) }
func (p packet) dstPort() uint16 { return binary.BigEndian.Uint16(p.b[p.l4+2:]) }

func (p packet) setSrcPort(v uint16) { binary.BigEndian.PutUint16(p.b[p.l4:], v) }
func (p packet) setDstPort(v uint16) { binary.BigEndian.PutUint16(p.b[p.l4+2:], v) }

// swapIPs, kaynak ve hedef adresleri yer değiştirir.
func (p packet) swapIPs() {
	if p.v6 {
		var t [16]byte
		copy(t[:], p.b[8:24])
		copy(p.b[8:24], p.b[24:40])
		copy(p.b[24:40], t[:])
		return
	}
	var t [4]byte
	copy(t[:], p.b[12:16])
	copy(p.b[12:16], p.b[16:20])
	copy(p.b[16:20], t[:])
}

// tcpFlags, TCP bayraklarını döner. UDP'de 0'dır.
func (p packet) tcpFlags() byte {
	if p.proto != protoTCP {
		return 0
	}
	return p.b[p.l4+13]
}

func (p packet) payload() []byte { return p.b[p.data:] }

// tcpSeq, TCP sıra numarasıdır.
func (p packet) tcpSeq() uint32 { return binary.BigEndian.Uint32(p.b[p.l4+4:]) }

// rstReply, bu TCP paketine karşı uçtan gelmiş gibi görünen bir RST kurar.
// Sıra numarası, paketi gönderenin beklediği numaradır; yoksa Windows RST'yi
// kabul etmez. Sağlama toplamları sıfırdır, gönderirken hesaplanır.
func (p packet) rstReply() []byte {
	const tcpHeader = 20
	out := make([]byte, p.l4+tcpHeader)
	copy(out, p.b[:p.l4])
	if p.v6 {
		binary.BigEndian.PutUint16(out[4:6], tcpHeader)
	} else {
		binary.BigEndian.PutUint16(out[2:4], uint16(len(out)))
		out[10], out[11] = 0, 0
	}
	r := packet{b: out, v6: p.v6, proto: protoTCP, l4: p.l4, data: len(out)}
	r.swapIPs()
	r.setSrcPort(p.dstPort())
	r.setDstPort(p.srcPort())
	t := out[p.l4:]
	copy(t[4:8], p.b[p.l4+8:p.l4+12])
	binary.BigEndian.PutUint32(t[8:12], p.tcpSeq()+uint32(len(p.payload())))
	t[12] = tcpHeader / 4 << 4
	t[13] = tcpRST | tcpACK
	return out
}

// withUDPPayload, aynı IP ve UDP başlıklarıyla ama yeni veriyle bir paket
// kurar. Uzunluk alanları güncellenir, sağlama toplamları sıfırlanır.
func (p packet) withUDPPayload(data []byte) []byte {
	out := make([]byte, 0, p.data+len(data))
	out = append(out, p.b[:p.data]...)
	out = append(out, data...)
	if p.v6 {
		binary.BigEndian.PutUint16(out[4:6], uint16(len(out)-40))
	} else {
		binary.BigEndian.PutUint16(out[2:4], uint16(len(out)))
		out[10], out[11] = 0, 0
	}
	binary.BigEndian.PutUint16(out[p.l4+4:], uint16(len(out)-p.l4))
	out[p.l4+6], out[p.l4+7] = 0, 0
	return out
}
