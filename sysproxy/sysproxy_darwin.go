//go:build darwin

package sysproxy

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

const networksetup = "/usr/sbin/networksetup"

const needsAdminExit = 14

// services, etkin ağ servislerinin adlarını döner (Wi-Fi, Ethernet...).
func services() ([]string, error) {
	return listServices(false)
}

// listServices, ağ servislerinin adlarını döner. withDisabled false ise
// kapalı servisler atlanır.
func listServices(withDisabled bool) ([]string, error) {
	out, err := exec.Command(networksetup, "-listallnetworkservices").Output()
	if err != nil {
		return nil, err
	}
	var list []string
	for i, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		// İlk satır açıklamadır; yıldızla başlayanlar kapalı servislerdir.
		if i == 0 || line == "" {
			continue
		}
		if strings.HasPrefix(line, "*") {
			if !withDisabled {
				continue
			}
			line = strings.TrimPrefix(line, "*")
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
		// Yetki yetmediğinde networksetup 14 ile çıkar.
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == needsAdminExit {
			return ErrNeedsAdmin
		}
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
	read := capture(pacURL)
	for _, svc := range list {
		e, err := read(svc)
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
	for svc := range prev {
		if err := apply(svc, pacURL); err != nil {
			// İzin yoksa hiçbir şey değişmemiştir, geri alınacak ayar da yok.
			if !errors.Is(err, ErrNeedsAdmin) {
				restore(prev)
			}
			return nil, err
		}
	}
	return prev, nil
}

// apply, bir servisin proxy ayarını levi-dpi'ye çevirir.
func apply(svc, pacURL string) error {
	err := run("-setautoproxyurl", svc, pacURL)
	if host, port := proxyAddr(pacURL); err == nil && host != "" {
		if err = run("-setwebproxy", svc, host, port); err == nil {
			err = run("-setsecurewebproxy", svc, host, port)
		}
	}
	return err
}

// extend, prev'de olmayan (açıldıktan sonra eklenen) servislere de ayarı
// yapar ve onların eski ayarını prev'e ekler. Eklenen servisleri döner.
func extend(prev saved, pacURL string) ([]string, error) {
	list, err := services()
	if err != nil {
		return nil, err
	}
	return extendWith(prev, list, capture(pacURL), func(svc string) error { return apply(svc, pacURL) })
}

// capture, bir servisin şimdiki ayarını eski ayar olarak kaydetmek üzere
// okur. Ölü proxy'ler kapalı sayılır; ölü bir SOCKS proxy (levi-dpi onu
// kullanmaz ama tarayıcılar ona da bakar) hemen kapatılır.
func capture(pacURL string) func(string) (entry, error) {
	dead := deadChecker(pacURL)
	return func(svc string) (entry, error) {
		e, err := current(svc)
		if err != nil {
			return e, err
		}
		if m, err := fields("-getsocksfirewallproxy", svc); err == nil &&
			m["Enabled"] == "Yes" && dead(m["Server"], m["Port"]) {
			run("-setsocksfirewallproxystate", svc, "off")
		}
		return sanitize(e, dead), nil
	}
}

// reapply, kayıttaki servislerden ayarı levi-dpi'yi artık göstermeyenleri
// (elle ya da başka bir programca değiştirilmiş olanları) yeniden ayarlar.
func reapply(prev saved, pacURL string) ([]string, error) {
	list, err := services()
	if err != nil {
		return nil, err
	}
	var fixed []string
	var firstErr error
	for _, svc := range list {
		if _, ok := prev[svc]; !ok {
			continue
		}
		cur, err := current(svc)
		if err != nil || matches(cur, pacURL) {
			continue
		}
		if err := apply(svc, pacURL); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		fixed = append(fixed, svc)
	}
	return fixed, firstErr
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
	// Artık olmayan bir servis (silinmiş bir bağlantı) geri yüklemeyi
	// yarıda kesmesin.
	exists := map[string]bool{}
	if all, err := listServices(true); err == nil {
		for _, svc := range all {
			exists[svc] = true
		}
	}
	var firstErr error
	for svc, e := range prev {
		if len(exists) > 0 && !exists[svc] {
			continue
		}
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
