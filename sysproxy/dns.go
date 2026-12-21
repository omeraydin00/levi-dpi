package sysproxy

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// deadDNS, bir servisin DNS ayarının "ölü" olup olmadığını söyler: bütün
// sunucular bu bilgisayarı gösteriyor ve hiçbiri cevap vermiyor. gecit gibi
// eski araçlar DNS'i 127.0.0.1 yapar; program kapanınca ayar kalırsa bütün
// internet bağlantı yokmuş gibi görünür. Liste boşsa (otomatik) ölü değildir.
func deadDNS(servers []string, alive func(string) bool) bool {
	if len(servers) == 0 {
		return false
	}
	for _, s := range servers {
		ip, err := netip.ParseAddr(s)
		if err != nil || !ip.IsLoopback() {
			return false
		}
	}
	for _, s := range servers {
		if alive(s) {
			return false
		}
	}
	return true
}

// dnsAlive, sunucunun DNS sorusuna cevap verip vermediğini söyler. Hata
// döndüren sunucu da canlı sayılır; yalnızca hiç cevap gelmemesi ya da
// portun kapalı olması ölü demektir.
func dnsAlive(server string) bool {
	return dnsAnswers(net.JoinHostPort(server, "53"))
}

func dnsAnswers(addr string) bool {
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "udp", addr)
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	_, err := r.LookupNetIP(ctx, "ip4", "apple.com")
	if err == nil {
		return true
	}
	var de *net.DNSError
	if errors.As(err, &de) && de.IsTimeout {
		return false
	}
	if errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(err.Error(), "connection refused") {
		return false
	}
	return true
}

// parseDNSServers, adres olan satırları alır; "There aren't any DNS
// Servers set" gibi açıklamalar atlanır.
func parseDNSServers(out string) []string {
	var list []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if _, err := netip.ParseAddr(line); err == nil {
			list = append(list, line)
		}
	}
	return list
}
