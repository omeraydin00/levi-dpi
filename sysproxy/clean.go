package sysproxy

import (
	"net"
	"net/url"
	"time"
)

// proxyAddr, PAC adresinden proxy'nin adresini çıkarır; PAC'ı sunan
// sunucu proxy'nin kendisidir.
func proxyAddr(pacURL string) (host, port string) {
	u, err := url.Parse(pacURL)
	if err != nil {
		return "", ""
	}
	host, port, err = net.SplitHostPort(u.Host)
	if err != nil {
		return "", ""
	}
	return host, port
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func listening(host, port string) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// deadChecker, bir proxy adresinin "ölü" olup olmadığını söyleyen fonksiyonu
// döner: bu bilgisayarı gösteren ama arkasında çalışan program olmayan bir
// proxy. Eski bir programdan kalmış böyle bir ayar interneti keser. Kendi
// adresimiz (ours) de ölü sayılır: kapanınca geri yazılmamalı.
func deadChecker(ours string) func(host, port string) bool {
	_, ourPort := proxyAddr(ours)
	return func(host, port string) bool {
		if !isLoopback(host) || port == "" {
			return false
		}
		if port == ourPort {
			return true
		}
		return !listening(host, port)
	}
}

// sanitize, eski ayardaki ölü proxy'leri kapalı sayar. levi-dpi kapanınca
// onları geri açmaz; internet düz çalışır.
func sanitize(e entry, dead func(host, port string) bool) entry {
	if e.Enabled && e.URL != "" {
		if u, err := url.Parse(e.URL); err == nil {
			port := u.Port()
			if port == "" {
				port = "80"
				if u.Scheme == "https" {
					port = "443"
				}
			}
			if dead(u.Hostname(), port) {
				e.Enabled = false
			}
		}
	}
	for _, hp := range []*hostPort{e.Web, e.Secure} {
		if hp != nil && hp.Enabled && dead(hp.Server, hp.Port) {
			hp.Enabled = false
		}
	}
	return e
}

// matches, bir servisin ayarının hâlâ levi-dpi'yi gösterip göstermediğini
// söyler. Web ve Secure boşsa (Windows) yalnızca PAC'a bakılır.
func matches(e entry, pacURL string) bool {
	if !e.Enabled || e.URL != pacURL {
		return false
	}
	host, port := proxyAddr(pacURL)
	for _, hp := range []*hostPort{e.Web, e.Secure} {
		if hp != nil && (!hp.Enabled || hp.Server != host || hp.Port != port) {
			return false
		}
	}
	return true
}
