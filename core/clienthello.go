package core

import "encoding/binary"

// helloInfo, ilk istemci verisindeki TLS ClientHello'nun konum bilgisidir.
// Bütün konumlar verinin başına göredir.
type helloInfo struct {
	recordLen int // ilk TLS kaydının gövde uzunluğu (5 baytlık başlık hariç)
	sniOff    int // sunucu adının başladığı bayt
	sniLen    int
}

const tlsRecordHeader = 5

// tlsRecordNeed, b bir TLS handshake kaydıyla başlıyorsa kaydın tamamı için
// gereken toplam bayt sayısını döner. Değilse 0 döner.
func tlsRecordNeed(b []byte) int {
	if len(b) < tlsRecordHeader {
		return 0
	}
	if b[0] != 0x16 || b[1] != 0x03 || b[2] > 0x04 {
		return 0
	}
	n := int(binary.BigEndian.Uint16(b[3:5]))
	if n == 0 || n > 16384+256 {
		return 0
	}
	return tlsRecordHeader + n
}

// looksLikeTLS, verinin TLS handshake kaydı olarak başlayıp başlamadığına bakar.
// İlk baytlar eksik olabilir; o yüzden eldeki kadarını karşılaştırır.
func looksLikeTLS(b []byte) bool {
	if len(b) == 0 || b[0] != 0x16 {
		return false
	}
	if len(b) > 1 && b[1] != 0x03 {
		return false
	}
	return true
}

// parseClientHello, tek kayıtlık bir ClientHello'yu çözer ve SNI konumunu bulur.
// SNI yoksa ya da veri ClientHello değilse ok=false döner.
func parseClientHello(b []byte) (info helloInfo, ok bool) {
	need := tlsRecordNeed(b)
	if need == 0 || len(b) < need {
		return info, false
	}
	info.recordLen = need - tlsRecordHeader
	p := b[:need]
	i := tlsRecordHeader

	// handshake başlığı: tip(1) + uzunluk(3)
	if len(p) < i+4 || p[i] != 0x01 {
		return info, false
	}
	i += 4
	// sürüm(2) + random(32)
	i += 34
	if i >= len(p) {
		return info, false
	}
	// session id
	i += 1 + int(p[i])
	if i+2 > len(p) {
		return info, false
	}
	// cipher suites
	i += 2 + int(binary.BigEndian.Uint16(p[i:]))
	if i+1 > len(p) {
		return info, false
	}
	// compression methods
	i += 1 + int(p[i])
	if i+2 > len(p) {
		return info, false
	}
	extEnd := i + 2 + int(binary.BigEndian.Uint16(p[i:]))
	i += 2
	if extEnd > len(p) {
		extEnd = len(p)
	}
	for i+4 <= extEnd {
		typ := binary.BigEndian.Uint16(p[i:])
		l := int(binary.BigEndian.Uint16(p[i+2:]))
		i += 4
		if i+l > extEnd {
			return info, false
		}
		if typ == 0 { // server_name
			// liste uzunluğu(2) + ad tipi(1) + ad uzunluğu(2) + ad
			if l < 5 || p[i+2] != 0 {
				return info, false
			}
			nl := int(binary.BigEndian.Uint16(p[i+3:]))
			if nl == 0 || 5+nl > l {
				return info, false
			}
			info.sniOff = i + 5
			info.sniLen = nl
			return info, true
		}
		i += l
	}
	return info, false
}

// sniName, ClientHello'daki sunucu adını döner.
func sniName(b []byte, info helloInfo) string {
	return string(b[info.sniOff : info.sniOff+info.sniLen])
}
