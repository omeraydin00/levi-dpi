package sysproxy

import (
	"net"
	"testing"
)

func TestDeadDNS(t *testing.T) {
	never := func(string) bool { return false }
	always := func(string) bool { return true }
	cases := []struct {
		servers []string
		alive   func(string) bool
		want    bool
	}{
		{nil, never, false},
		{[]string{"127.0.0.1"}, never, true},
		{[]string{"127.0.0.1", "::1"}, never, true},
		{[]string{"127.0.0.1"}, always, false},
		{[]string{"127.0.0.1", "1.1.1.1"}, never, false},
		{[]string{"192.168.1.1"}, never, false},
	}
	for _, c := range cases {
		if got := deadDNS(c.servers, c.alive); got != c.want {
			t.Errorf("deadDNS(%v) = %v, istenen %v", c.servers, got, c.want)
		}
	}
}

func TestParseDNSServers(t *testing.T) {
	if got := parseDNSServers("There aren't any DNS Servers set on Wi-Fi.\n"); len(got) != 0 {
		t.Fatalf("boş olmalıydı: %v", got)
	}
	got := parseDNSServers("127.0.0.1\n::1\n")
	if len(got) != 2 || got[0] != "127.0.0.1" || got[1] != "::1" {
		t.Fatalf("beklenmeyen: %v", got)
	}
}

func TestDNSAnswers(t *testing.T) {
	// Kapalı port: bağlantı reddedilir.
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := pc.LocalAddr().String()
	pc.Close()
	if dnsAnswers(closed) {
		t.Error("kapalı port canlı sayıldı")
	}

	// Dinleyen ama hiç cevap vermeyen sunucu.
	silent, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	if dnsAnswers(silent.LocalAddr().String()) {
		t.Error("cevap vermeyen sunucu canlı sayıldı")
	}

	// Her soruya "reddedildi" diyen sunucu canlıdır.
	refuser, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer refuser.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := refuser.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 12 {
				continue
			}
			resp := append([]byte(nil), buf[:n]...)
			resp[2] |= 0x80            // yanıt
			resp[3] = resp[3]&0xf0 | 5 // REFUSED
			refuser.WriteTo(resp, from)
		}
	}()
	if !dnsAnswers(refuser.LocalAddr().String()) {
		t.Error("cevap veren sunucu ölü sayıldı")
	}
}
