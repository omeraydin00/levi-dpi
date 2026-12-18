package core

import (
	"bytes"
	"encoding/binary"
	"net"
	"sort"
	"time"
)

// Anchor, bir konumun neye göre ölçüldüğünü söyler.
type Anchor int

const (
	FromStart  Anchor = iota // verinin başı
	FromSNI                  // sunucu adının başı
	FromSNIMid               // sunucu adının ortası
	FromSNIEnd               // sunucu adının sonu
)

// Pos, ClientHello içinde bir konumdur.
type Pos struct {
	Anchor Anchor
	Off    int
}

// Strategy, ilk istemci verisinin (TLS ClientHello) karşıya nasıl
// gönderileceğini tarif eder. Boş bir Strategy veriyi olduğu gibi yollar.
type Strategy struct {
	Name string
	Desc string

	// Record doluysa ClientHello bu noktada iki TLS kaydına bölünür.
	Record *Pos
	// Splits, TCP düzeyinde ayrı ayrı gönderilecek parçaların sınırlarıdır.
	Splits []Pos
	// OOB, son sınırdan hemen önce araya bir "acil" bayt koyar. Sunucu bu
	// baytı akıştan atar, aradaki cihaz ise adın içinde görür.
	OOB bool
	// Disorder, son sınırdan önceki parçayı TTL=1 ile yollar. Parça ilk
	// yönlendiricide düşer, işletim sistemi yeniden gönderir; böylece
	// parçalar karşıya ters sırada ulaşır.
	Disorder bool
	// Delay, parçalar arasında beklenecek süredir.
	Delay time.Duration
}

func (s Strategy) plain() bool {
	return s.Record == nil && len(s.Splits) == 0
}

func sniMid() Pos { return Pos{FromSNIMid, 0} }

// Strategies, otomatik kipte sırayla denenen yöntemlerdir. Sıra, en az
// yan etkili olandan en agresif olana doğrudur.
var Strategies = []Strategy{
	{
		Name: "duz",
		Desc: "değişiklik yok",
	},
	{
		Name:   "kayit",
		Desc:   "ClientHello'yu adın ortasında iki TLS kaydına ayır",
		Record: &Pos{FromSNIMid, 0},
	},
	{
		Name:   "bol",
		Desc:   "ClientHello'yu ilk baytta ve adın ortasında böl",
		Splits: []Pos{{FromStart, 1}, sniMid()},
	},
	{
		Name:   "kayit-bol",
		Desc:   "iki TLS kaydına ayır, ayrıca TCP'de böl",
		Record: &Pos{FromSNIMid, 0},
		Splits: []Pos{{FromStart, 1}, sniMid()},
	},
	{
		Name:   "acil",
		Desc:   "adın ortasına acil (OOB) bayt koy",
		Splits: []Pos{sniMid()},
		OOB:    true,
	},
	{
		Name:     "ters",
		Desc:     "parçaları ters sırada ulaştır (TTL=1)",
		Splits:   []Pos{{FromStart, 1}, sniMid()},
		Disorder: true,
	},
	{
		Name:     "kayit-ters",
		Desc:     "iki TLS kaydına ayır ve ters sırada ulaştır",
		Record:   &Pos{FromSNIMid, 0},
		Splits:   []Pos{sniMid()},
		Disorder: true,
	},
}

// StrategyByName, adı verilen yöntemi bulur.
func StrategyByName(name string) (Strategy, bool) {
	for _, s := range Strategies {
		if s.Name == name {
			return s, true
		}
	}
	return Strategy{}, false
}

func (p Pos) resolve(info helloInfo) int {
	switch p.Anchor {
	case FromSNI:
		return info.sniOff + p.Off
	case FromSNIMid:
		return info.sniOff + info.sniLen/2 + p.Off
	case FromSNIEnd:
		return info.sniOff + info.sniLen + p.Off
	}
	return p.Off
}

// plan, veriyi ve parça sınırlarını yönteme göre hazırlar.
func (s Strategy) plan(first []byte) (buf []byte, cuts []int) {
	info, ok := parseClientHello(first)
	if !ok || s.plain() {
		return first, nil
	}
	for _, p := range s.Splits {
		cuts = append(cuts, p.resolve(info))
	}
	buf = first
	if s.Record != nil {
		at := s.Record.resolve(info)
		recEnd := tlsRecordHeader + info.recordLen
		if at > tlsRecordHeader && at < recEnd {
			out := make([]byte, 0, len(first)+tlsRecordHeader)
			out = append(out, first[:3]...)
			out = binary.BigEndian.AppendUint16(out, uint16(at-tlsRecordHeader))
			out = append(out, first[tlsRecordHeader:at]...)
			out = append(out, first[:3]...)
			out = binary.BigEndian.AppendUint16(out, uint16(recEnd-at))
			out = append(out, first[at:]...)
			buf = out
			// Kayıt sınırından sonraki her konum, araya giren ikinci
			// başlık kadar kayar.
			for i, c := range cuts {
				if c >= at {
					cuts[i] = c + tlsRecordHeader
				}
			}
		}
	}
	sort.Ints(cuts)
	uniq := cuts[:0]
	for _, c := range cuts {
		if c <= 0 || c >= len(buf) {
			continue
		}
		if len(uniq) > 0 && uniq[len(uniq)-1] == c {
			continue
		}
		uniq = append(uniq, c)
	}
	return buf, uniq
}

// send, ilk istemci verisini yönteme göre c'ye yazar.
func (s Strategy) send(c net.Conn, first []byte) error {
	buf, cuts := s.plan(first)
	if len(cuts) == 0 {
		_, err := c.Write(buf)
		return err
	}
	tc, _ := c.(*net.TCPConn)
	start := 0
	for i, cut := range cuts {
		seg := buf[start:cut]
		last := i == len(cuts)-1
		var err error
		switch {
		case last && s.OOB && tc != nil:
			err = sendOOB(tc, append(append([]byte{}, seg...), 'x'))
		case last && s.Disorder && tc != nil:
			err = writeLowTTL(tc, seg)
		default:
			_, err = c.Write(seg)
		}
		if err != nil {
			return err
		}
		if s.Delay > 0 {
			time.Sleep(s.Delay)
		}
		start = cut
	}
	_, err := c.Write(buf[start:])
	return err
}

// writeLowTTL, parçayı TTL=1 ile yollar ve TTL'i eski değerine döndürür.
func writeLowTTL(tc *net.TCPConn, seg []byte) error {
	restore, err := setTTL(tc, 1)
	if err != nil {
		_, werr := tc.Write(seg)
		return werr
	}
	_, werr := tc.Write(seg)
	restore()
	return werr
}

// sendHTTP, şifresiz HTTP isteğini Host başlığının ortasından bölerek yollar.
func sendHTTP(c net.Conn, first []byte) error {
	cut := httpHostCut(first)
	if cut <= 0 {
		_, err := c.Write(first)
		return err
	}
	if _, err := c.Write(first[:cut]); err != nil {
		return err
	}
	_, err := c.Write(first[cut:])
	return err
}

// httpHostCut, Host başlığının değerinin ortasını bulur. Bulamazsa 0 döner.
func httpHostCut(b []byte) int {
	end := bytes.Index(b, []byte("\r\n\r\n"))
	if end < 0 {
		end = len(b)
	}
	head := b[:end]
	i := bytes.Index(bytes.ToLower(head), []byte("\r\nhost:"))
	if i < 0 {
		return 0
	}
	v := i + len("\r\nhost:")
	e := bytes.Index(head[v:], []byte("\r\n"))
	if e < 0 {
		e = len(head) - v
	}
	if e < 2 {
		return 0
	}
	return v + e/2
}

// httpHost, HTTP isteğindeki Host başlığının değerini (portsuz) döner.
func httpHost(b []byte) string {
	end := bytes.Index(b, []byte("\r\n\r\n"))
	if end < 0 {
		end = len(b)
	}
	head := b[:end]
	i := bytes.Index(bytes.ToLower(head), []byte("\r\nhost:"))
	if i < 0 {
		return ""
	}
	v := head[i+len("\r\nhost:"):]
	if e := bytes.Index(v, []byte("\r\n")); e >= 0 {
		v = v[:e]
	}
	host := string(bytes.TrimSpace(v))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

// looksLikeHTTP, verinin bir HTTP isteğiyle başlayıp başlamadığına bakar.
func looksLikeHTTP(b []byte) bool {
	for _, m := range []string{"GET ", "POST ", "HEAD ", "PUT ", "DELETE ", "OPTIONS ", "PATCH "} {
		if bytes.HasPrefix(b, []byte(m)) {
			return true
		}
	}
	return false
}
