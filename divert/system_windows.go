//go:build windows

package divert

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// WinDivert 2.2.2'nin resmi, imzalı dosyaları (LGPLv3). Kaynak:
// https://github.com/basil00/WinDivert/releases/tag/v2.2.2
//
//go:embed bin/WinDivert.dll bin/WinDivert64.sys
var driverFiles embed.FS

// install, sürücü dosyalarını yalnızca yöneticinin yazabildiği Program
// Files altına çıkarır ve klasörü döner. Kullanıcının yazabildiği bir
// klasörden yönetici olarak DLL yüklemek güvenli olmaz.
func install() (string, error) {
	base := os.Getenv("ProgramFiles")
	if base == "" {
		base = `C:\Program Files`
	}
	dir := filepath.Join(base, "levi-dpi", "windivert-2.2.2")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, name := range []string{"WinDivert.dll", "WinDivert64.sys"} {
		data, err := driverFiles.ReadFile("bin/" + name)
		if err != nil {
			return "", err
		}
		p := filepath.Join(dir, name)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			// Sürücü çalışırken .sys dosyası kilitli olabilir.
			return "", fmt.Errorf("%s yazılamadı: %w", name, err)
		}
	}
	return dir, nil
}

// IsAdmin, programın yönetici olarak çalışıp çalışmadığını söyler.
func IsAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// hidden, komutu konsol penceresi açmadan çalıştırır.
func hidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}

const firewallRule = "levi-dpi"

// allowInbound, motorun yansıtılan bağlantıları kabul ettiği port için
// Windows Güvenlik Duvarı'na izin ekler. Yansıtılan paketler dışarıdan
// geliyormuş gibi göründüğü için güvenlik duvarı bunları süzebilir.
func allowInbound(port int) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	hidden("netsh", "advfirewall", "firewall", "delete", "rule", "name="+firewallRule)
	return hidden("netsh", "advfirewall", "firewall", "add", "rule",
		"name="+firewallRule, "dir=in", "action=allow", "protocol=TCP",
		"localport="+strconv.Itoa(port), "program="+exe, "profile=any")
}

var procFlushDNS = windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache")

// flushDNS, Windows'un DNS önbelleğini boşaltır. Önbellekte kalmış engel
// sayfası yanıtları böylece yeniden sorulur.
func flushDNS() {
	if procFlushDNS.Find() == nil {
		procFlushDNS.Call()
	}
}

// Dial, levi-dpi'nin kendi bağlantılarını açar. Paketler markTTL ile
// işaretlenir; WinDivert filtreleri bunları yakalamaz.
func Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 8 * time.Second, Control: markControl}
	return d.DialContext(ctx, network, addr)
}

func markControl(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		h := windows.Handle(fd)
		switch network {
		case "tcp6", "udp6":
			serr = windows.SetsockoptInt(h, windows.IPPROTO_IPV6, windows.IPV6_UNICAST_HOPS, markTTL)
		default:
			serr = windows.SetsockoptInt(h, windows.IPPROTO_IP, windows.IP_TTL, markTTL)
		}
	})
	if err != nil {
		return err
	}
	return serr
}
