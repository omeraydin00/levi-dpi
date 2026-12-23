// Package desktop, masaüstünde (macOS, Windows) proxy'yi başlatıp sistem
// ayarını yapan ortak kısımdır. Komut satırı ve menü çubuğu uygulaması
// bunu kullanır.
package desktop

import (
	"errors"
	"fmt"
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
	System   bool   // sistem proxy ayarını yap
	// Dial boş değilse dışarı çıkan bütün bağlantılar bununla açılır.
	// Windows'ta derin kip, kendi bağlantılarını ayırt etmek için kullanır.
	Dial core.DialFunc
	Logf func(format string, args ...any)
}

// Session, çalışan bir proxy'dir.
type Session struct {
	Engine  *core.Engine
	Proxy   *core.Proxy
	system  bool
	done    chan struct{}
	stopped chan struct{}
	release func()
	// helper, ayarı yönetici izniyle yapan yardımcıya bağlantıdır; yalnızca
	// izin gereken Mac'lerde kullanılır.
	helper *helperConn
}

// Start, proxy'yi başlatır ve istenmişse sistem proxy ayarını yapar.
func Start(c Config) (*Session, error) {
	fallback := c.Port == 0
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	engine, err := core.NewEngine(core.Options{Strategy: c.Strategy, Logf: c.Logf, Dial: c.Dial})
	if err != nil {
		return nil, err
	}
	proxy, err := core.ListenProxy(engine, fmt.Sprintf("127.0.0.1:%d", c.Port))
	if err != nil && fallback {
		// Varsayılan port başka bir programdaysa boş bir port alınır; PAC
		// adresi ve kaydedilen port onu gösterir.
		var err2 error
		if proxy, err2 = core.ListenProxy(engine, "127.0.0.1:0"); err2 == nil {
			err = nil
			if c.Logf != nil {
				c.Logf("port %d dolu, %d kullanılıyor", c.Port, proxy.Port())
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("port %d açılamadı: %w", c.Port, err)
	}
	s := &Session{Engine: engine, Proxy: proxy}
	if c.System {
		fixDNS(c.Logf)
		err := sysproxy.Enable(s.PACURL())
		if errors.Is(err, sysproxy.ErrNeedsAdmin) {
			if s.helper, err = dialHelper(proxy.Port(), c.Logf); err == nil {
				return s, nil
			}
		}
		if err != nil {
			proxy.Close()
			return nil, fmt.Errorf("sistem proxy ayarı yapılamadı: %w", err)
		}
		s.system = true
		s.release = holdOwner()
		savePort(s.Proxy.Port())
		s.done = make(chan struct{})
		s.stopped = make(chan struct{})
		go func() {
			defer close(s.stopped)
			keep(s.PACURL(), s.done, c.Logf)
		}()
	}
	return s, nil
}

// keep, done kapanana kadar yeni eklenen ağ bağlantılarına da proxy ayarını yapar,
// sonradan değiştirilen ayarı geri yazar.
// Ör. iPhone USB ile bağlanıp internet paylaşınca macOS yeni bir servis
// açar; ayar yapılmazsa o bağlantıda engelli siteler açılmaz.
//
// Mac'te ayar dosyası değişmediyse networksetup çalıştırılmaz (her kontrol
// on kadar süreç başlatır); yine de beş dakikada bir tam kontrol yapılır.
//
// Ayar başka bir yerden tümüyle geri alınmışsa (ör. temizleyici uykuda
// uygulamayı kapanmış sandıysa) baştan yapılır.
func keep(pacURL string, done <-chan struct{}, logf func(string, ...any)) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	var stamp string
	var full time.Time
	for {
		select {
		case <-done:
			return
		case <-t.C:
			if now := sysproxy.Stamp(); now != "" && now == stamp && time.Since(full) < 5*time.Minute {
				continue
			}
			again, err := sysproxy.Reenable(pacURL)
			if again && logf != nil {
				logf("geri alınmış proxy ayarı yeniden yapıldı")
			}
			if err != nil && logf != nil {
				logf("proxy ayarı yeniden yapılamadı: %v", err)
			}
			added, fixed, err := sysproxy.Refresh(pacURL)
			fixDNS(logf)
			// Düzeltme dosyayı yeniden yazmış olabilir; damga ondan sonra alınır.
			stamp, full = sysproxy.Stamp(), time.Now()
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

// fixDNS, eski bir programdan kalan ve artık cevap vermeyen yerel DNS
// ayarını otomatiğe çevirir. levi-dpi adları kendisi çözdüğü için bu ayar
// ona dokunmaz, ama diğer programlarda internet yokmuş gibi görünür.
func fixDNS(logf func(string, ...any)) {
	fixed, err := sysproxy.FixDeadDNS()
	if logf == nil {
		return
	}
	for _, svc := range fixed {
		logf("çalışmayan DNS ayarı otomatiğe çevrildi: %s", svc)
	}
	if err != nil {
		logf("çalışmayan DNS ayarı düzeltilemedi: %v", err)
	}
}

// PACURL, otomatik proxy dosyasının adresidir.
func (s *Session) PACURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/proxy.pac", s.Proxy.Port())
}

// Stop, sistem ayarını geri alır ve proxy'yi kapatır.
func (s *Session) Stop() error {
	var err error
	if s.helper != nil {
		err = s.helper.close()
		s.helper = nil
	}
	if s.system {
		close(s.done)
		// İzleme o an ayarı yeniden yapıyor olabilir; bitmesi beklenmezse
		// geri alınan ayarı arkadan yeniden açabilir.
		<-s.stopped
		err = sysproxy.Disable()
		clearPort()
		s.release()
		s.system = false
	}
	s.Proxy.Close()
	return err
}
