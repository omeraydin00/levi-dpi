//go:build darwin

package sysproxy

import "os/exec"

// FixDeadDNS, DNS'i bu bilgisayarı gösteren ama orada cevap veren bir
// program olmayan ağ servislerinin DNS ayarını otomatiğe çevirir ve
// düzeltilen servislerin adlarını döner.
func FixDeadDNS() ([]string, error) {
	list, err := services()
	if err != nil {
		return nil, err
	}
	var fixed []string
	var first error
	for _, svc := range list {
		out, err := exec.Command(networksetup, "-getdnsservers", svc).Output()
		if err != nil || !deadDNS(parseDNSServers(string(out)), dnsAlive) {
			continue
		}
		if err := run("-setdnsservers", svc, "Empty"); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		fixed = append(fixed, svc)
	}
	return fixed, first
}
