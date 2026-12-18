//go:build darwin

package sysproxy

import (
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"strings"
)

const networksetup = "/usr/sbin/networksetup"

// services, etkin ağ servislerinin adlarını döner (Wi-Fi, Ethernet...).
func services() ([]string, error) {
	out, err := exec.Command(networksetup, "-listallnetworkservices").Output()
	if err != nil {
		return nil, err
	}
	var list []string
	for i, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		// İlk satır açıklamadır; yıldızla başlayanlar kapalı servislerdir.
		if i == 0 || line == "" || strings.HasPrefix(line, "*") {
			continue
		}
		list = append(list, line)
	}
	return list, nil
}

// fields, networksetup'ın "Anahtar: değer" satırlarını okur.
func fields(args ...string) (map[string]string, error) {
	out, err := exec.Command(networksetup, args...).Output()
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m, nil
}

func current(service string) (entry, error) {
	m, err := fields("-getautoproxyurl", service)
	if err != nil {
		return entry{}, err
	}
	var e entry
	if v := m["URL"]; v != "(null)" {
		e.URL = v
	}
	e.Enabled = m["Enabled"] == "Yes"
	for _, p := range []struct {
		get string
		dst **hostPort
	}{{"-getwebproxy", &e.Web}, {"-getsecurewebproxy", &e.Secure}} {
		m, err := fields(p.get, service)
		if err != nil {
			return entry{}, err
		}
		*p.dst = &hostPort{Enabled: m["Enabled"] == "Yes", Server: m["Server"], Port: m["Port"]}
	}
	return e, nil
}

func run(args ...string) error {
	out, err := exec.Command(networksetup, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("networksetup %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func enable(pacURL string) (saved, error) {
	list, err := services()
	if err != nil {
		return nil, err
	}
	prev := saved{}
	for _, svc := range list {
		e, err := current(svc)
		if err != nil {
			continue
		}
		prev[svc] = e
	}
	if len(prev) == 0 {
		return nil, fmt.Errorf("etkin ağ servisi bulunamadı")
	}
	// PAC'ı okumayan programlar için aynı proxy, HTTP ve HTTPS proxy olarak
	// da yazılır. PAC'taki yerel adres istisnaları sistemin istisna
	// listesinde zaten var; proxy yerel adreslere de doğrudan bağlanır.
	host, port := proxyAddr(pacURL)
	for svc := range prev {
		err := run("-setautoproxyurl", svc, pacURL)
		if err == nil && host != "" {
			if err = run("-setwebproxy", svc, host, port); err == nil {
				err = run("-setsecurewebproxy", svc, host, port)
			}
		}
		if err != nil {
			restore(prev)
			return nil, err
		}
	}
	return prev, nil
}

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

func restoreHostPort(svc, set, state string, p *hostPort) error {
	if p != nil && p.Server != "" {
		if err := run(set, svc, p.Server, p.Port); err != nil || p.Enabled {
			return err
		}
	}
	// Eski kayıtta bilgi yoksa ya da kapalıysa kapat.
	return run(state, svc, "off")
}

func restore(prev saved) error {
	var firstErr error
	for svc, e := range prev {
		var err error
		if e.URL != "" {
			if err = run("-setautoproxyurl", svc, e.URL); err == nil && !e.Enabled {
				err = run("-setautoproxystate", svc, "off")
			}
		} else {
			// Adresi boşaltmanın tek yolu boşluk vermek; sonra kapat.
			run("-setautoproxyurl", svc, " ")
			err = run("-setautoproxystate", svc, "off")
		}
		if err2 := restoreHostPort(svc, "-setwebproxy", "-setwebproxystate", e.Web); err == nil {
			err = err2
		}
		if err2 := restoreHostPort(svc, "-setsecurewebproxy", "-setsecurewebproxystate", e.Secure); err == nil {
			err = err2
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
