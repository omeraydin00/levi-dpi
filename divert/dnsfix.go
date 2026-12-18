package divert

import (
	"errors"
	"net/netip"
	"strings"
	"sync"

	"golang.org/x/net/dns/dnsmessage"

	"levi-dpi/core"
)

// dnsQuestion, yanıttaki ilk sorunun adını ve tipini döner.
func dnsQuestion(msg []byte) (name string, typ dnsmessage.Type, ok bool) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || !h.Response {
		return "", 0, false
	}
	q, err := p.Question()
	if err != nil {
		return "", 0, false
	}
	return strings.TrimSuffix(q.Name.String(), "."), q.Type, true
}

// answerIPs, yanıttaki A ve AAAA kayıtlarının adresleridir.
func answerIPs(msg []byte) []netip.Addr {
	var p dnsmessage.Parser
	if _, err := p.Start(msg); err != nil {
		return nil
	}
	if err := p.SkipAllQuestions(); err != nil {
		return nil
	}
	var out []netip.Addr
	for {
		h, err := p.AnswerHeader()
		if err != nil {
			return out
		}
		switch h.Type {
		case dnsmessage.TypeA:
			r, err := p.AResource()
			if err != nil {
				return out
			}
			out = append(out, netip.AddrFrom4(r.A))
		case dnsmessage.TypeAAAA:
			r, err := p.AAAAResource()
			if err != nil {
				return out
			}
			out = append(out, netip.AddrFrom16(r.AAAA))
		default:
			if err := p.SkipAnswer(); err != nil {
				return out
			}
		}
	}
}

// hasBlockPage, yanıtta sağlayıcının engel sayfası adresi var mı.
func hasBlockPage(msg []byte) bool {
	for _, ip := range answerIPs(msg) {
		if core.IsBlockPage(ip.Unmap().String()) {
			return true
		}
	}
	return false
}

// queryFor, yanıttaki soruyla aynı kimliği taşıyan bir sorgu kurar.
func queryFor(resp []byte) ([]byte, error) {
	var p dnsmessage.Parser
	h, err := p.Start(resp)
	if err != nil {
		return nil, err
	}
	q, err := p.Question()
	if err != nil {
		return nil, err
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, RecursionDesired: true})
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(q); err != nil {
		return nil, err
	}
	return b.Finish()
}

// keepV4, yanıtta yalnızca CNAME ve A kayıtlarını bırakır ve A adreslerini
// döner. Engelli adlar için uygulama böylece IPv4'e gider; IPv4
// bağlantıları motora çevrilebilir. HTTPS kayıtları da atılır, çünkü içlerinde
// IPv6 ipucu ve ECH bilgisi olabilir.
func keepV4(msg []byte) ([]byte, []netip.Addr, error) {
	var m dnsmessage.Message
	if err := m.Unpack(msg); err != nil {
		return nil, nil, err
	}
	if len(m.Questions) == 0 {
		return nil, nil, errors.New("dns: soru yok")
	}
	var ips []netip.Addr
	kept := m.Answers[:0]
	for _, a := range m.Answers {
		switch r := a.Body.(type) {
		case *dnsmessage.AResource:
			ips = append(ips, netip.AddrFrom4(r.A))
			kept = append(kept, a)
		case *dnsmessage.CNAMEResource:
			kept = append(kept, a)
		}
	}
	m.Answers = kept
	extra := m.Additionals[:0]
	for _, a := range m.Additionals {
		if a.Header.Type == dnsmessage.TypeOPT {
			extra = append(extra, a)
		}
	}
	m.Additionals = extra
	out, err := m.Pack()
	if err != nil {
		return nil, nil, err
	}
	return out, ips, nil
}

// nameSet, engelli olduğu anlaşılan sitelerdir (core.SiteKey biçiminde).
type nameSet struct {
	mu sync.Mutex
	m  map[string]bool
}

func newNameSet() *nameSet { return &nameSet{m: make(map[string]bool)} }

// add, siteyi ekler; yeni eklendiyse true döner.
func (s *nameSet) add(name string) bool {
	key := core.SiteKey(name)
	if key == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m[key] {
		return false
	}
	s.m[key] = true
	return true
}

func (s *nameSet) has(name string) bool {
	key := core.SiteKey(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[key]
}

func (s *nameSet) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}
