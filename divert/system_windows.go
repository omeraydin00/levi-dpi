//go:build windows

package divert

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// InstallDir, kurulum programının levi-dpi'yi koyduğu klasördür.
func InstallDir() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "levi-dpi"), nil
}

// driverDir, WinDivert dosyalarının klasörünü döner. Dosyaları kurulum
// programı koyar (divert/bin: WinDivert 2.2.2'nin resmi dosyaları,
// https://github.com/basil00/WinDivert/releases/tag/v2.2.2). Yalnızca
// yöneticinin yazabildiği Program Files'a bakılır; kullanıcının yazabildiği
// bir klasörden yönetici olarak DLL yüklemek güvenli olmaz.
func driverDir() (string, error) {
	base, err := InstallDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "windivert-2.2.2")
	for _, name := range []string{"WinDivert.dll", "WinDivert64.sys"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return "", errors.New("sürücü kurulu değil, levi-dpi'yi kurulum programıyla kur")
		}
	}
	return dir, nil
}

// CleanUp, program kaldırılırken güvenlik duvarı iznini siler ve sürücüyü
// durdurur; çalışan sürücünün dosyası silinemez. GoodbyeDPI gibi araçlar
// aynı adlı sürücüyü kendi klasöründen yükler, ona dokunulmaz.
func CleanUp() error {
	hidden("netsh", "advfirewall", "firewall", "delete", "rule", "name="+firewallRule)

	dir, err := InstallDir()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService("WinDivert")
	if err != nil {
		return nil // sürücü yüklü değil
	}
	defer s.Close()
	c, err := s.Config()
	if err != nil {
		return err
	}
	if !strings.Contains(strings.ToLower(c.BinaryPathName), strings.ToLower(dir)+`\`) {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return err
	}
	return nil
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
