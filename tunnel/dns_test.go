package tunnel

import (
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func query(t *testing.T, typ dnsmessage.Type) []byte {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 0x1234, RecursionDesired: true})
	b.StartQuestions()
	b.Question(dnsmessage.Question{
		Name:  dnsmessage.MustNewName("ornek.com."),
		Type:  typ,
		Class: dnsmessage.ClassINET,
	})
	q, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestAAAAFilter(t *testing.T) {
	if !isAAAA(query(t, dnsmessage.TypeAAAA)) {
		t.Error("AAAA sorgusu tanınmadı")
	}
	if isAAAA(query(t, dnsmessage.TypeA)) {
		t.Error("A sorgusu AAAA sayıldı")
	}
	if isAAAA([]byte{1, 2, 3}) {
		t.Error("bozuk sorgu AAAA sayıldı")
	}

	q := query(t, dnsmessage.TypeAAAA)
	var p dnsmessage.Parser
	h, err := p.Start(emptyAnswer(q))
	if err != nil {
		t.Fatal(err)
	}
	if h.ID != 0x1234 || !h.Response || h.RCode != dnsmessage.RCodeSuccess || !h.RecursionAvailable {
		t.Errorf("başlık beklenen gibi değil: %+v", h)
	}
	qs, err := p.AllQuestions()
	if err != nil || len(qs) != 1 || qs[0].Type != dnsmessage.TypeAAAA {
		t.Errorf("soru korunmadı: %v, %v", qs, err)
	}
	if as, err := p.AllAnswers(); err != nil || len(as) != 0 {
		t.Errorf("yanıt boş olmalıydı: %v, %v", as, err)
	}
	// Sorgunun kendisi değişmemeli.
	if q[2]&0x80 != 0 {
		t.Error("özgün sorgu değiştirildi")
	}
}
