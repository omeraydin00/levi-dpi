// Package desktop, masaüstünde (macOS, Windows) proxy'yi başlatıp sistem
// ayarını yapan ortak kısımdır. Komut satırı ve menü çubuğu uygulaması
// bunu kullanır.
package desktop

import (
	"fmt"
	"net"
	"time"

	"levi-dpi/core"
	"levi-dpi/sysproxy"
)

// DefaultPort, proxy'nin varsayılan portudur.
const DefaultPort = 1923

// Config, bir oturumun ayarlarıdır.
type Config struct {
	Port     int    // 0 ise DefaultPort
	Strategy string // boş ya da "oto": otomatik
	LAN      bool   // aynı ağdaki cihazlara da aç
	System   bool   // sistem proxy ayarını yap
	// Dial boş değilse dışarı çıkan bütün bağlantılar bununla açılır.
	// Windows'ta derin kip, kendi bağlantılarını ayırt etmek için kullanır.
	Dial core.DialFunc
	Logf func(format string, args ...any)
}

// Session, çalışan bir proxy'dir.
type Session struct {
	Engine *core.Engine
	Proxy  *core.Proxy
	system bool
	done   chan struct{}
}

// Start, proxy'yi başlatır ve istenmişse sistem proxy ayarını yapar.
func Start(c Config) (*Session, error) {
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	engine, err := core.NewEngine(core.Options{Strategy: c.Strategy, Logf: c.Logf, Dial: c.Dial})
	if err != nil {
		return nil, err
	}
	host := "127.0.0.1"
	if c.LAN {
		host = "0.0.0.0"
	}
	proxy, err := core.ListenProxy(engine, fmt.Sprintf("%s:%d", host, c.Port))
	if err != nil {
		return nil, fmt.Errorf("port %d açılamadı: %w", c.Port, err)
	}
	s := &Session{Engine: engine, Proxy: proxy}
	if c.System {
		if err := sysproxy.Enable(s.PACURL("127.0.0.1")); err != nil {
			proxy.Close()
			return nil, fmt.Errorf("sistem proxy ayarı yapılamadı: %w", err)
		}
		s.system = true
		savePort(s.Proxy.Port())
		s.done = make(chan struct{})
		go s.watch(c.Logf)
	}
	return s, nil
}

// watch, açıkken yeni eklenen ağ bağlantılarına da proxy ayarını yapar,
// sonradan değiştirilen ayarı geri yazar.
// Ör. iPhone USB ile bağlanıp internet paylaşınca macOS yeni bir servis
// açar; ayar yapılmazsa o bağlantıda engelli siteler açılmaz.
func (s *Session) watch(logf func(string, ...any)) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			added, fixed, err := sysproxy.Refresh(s.PACURL("127.0.0.1"))
			if logf == nil {
				continue
			}
			for _, svc := range added {
				logf("yeni bağlantıya proxy ayarı yapıldı: %s", svc)
			}
			for _, svc := range fixed {
				logf("değiştirilmiş proxy ayarı düzeltildi: %s", svc)
			}
			if err != nil {
				logf("yeni bağlantıya proxy ayarı yapılamadı: %v", err)
			}
		}
	}
}

// PACURL, verilen adresten erişilen otomatik proxy dosyasının adresidir.
func (s *Session) PACURL(host string) string {
	return fmt.Sprintf("http://%s:%d/proxy.pac", host, s.Proxy.Port())
}

// Stop, sistem ayarını geri alır ve proxy'yi kapatır.
func (s *Session) Stop() error {
	var err error
	if s.system {
		close(s.done)
		err = sysproxy.Disable()
		clearPort()
		s.system = false
	}
	s.Proxy.Close()
	return err
}

// LANAddrs, bu bilgisayarın yerel ağdaki IPv4 adreslerini döner.
func LANAddrs() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP.To4()
		if ip == nil || !ip.IsPrivate() {
			continue
		}
		out = append(out, ip.String())
	}
	return out
}
