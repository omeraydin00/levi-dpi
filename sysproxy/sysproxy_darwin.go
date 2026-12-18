//go:build darwin

package sysproxy

import (
	"fmt"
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

func current(service string) (entry, error) {
	out, err := exec.Command(networksetup, "-getautoproxyurl", service).Output()
	if err != nil {
		return entry{}, err
	}
	var e entry
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "URL":
			if v != "(null)" {
				e.URL = v
			}
		case "Enabled":
			e.Enabled = v == "Yes"
		}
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
	for svc := range prev {
		if err := run("-setautoproxyurl", svc, pacURL); err != nil {
			restore(prev)
			return nil, err
		}
	}
	return prev, nil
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
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
