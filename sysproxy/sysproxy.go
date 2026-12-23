// Package sysproxy, işletim sisteminin otomatik proxy (PAC) ayarını açıp
// kapatır ve kapatırken eski ayarı geri yükler.
package sysproxy

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// ErrNeedsAdmin, ağ ayarını değiştirmek için yönetici izni gerektiğinde döner:
// Mac'te sistem ayarları için parola istenmesi seçilmişse ya da kullanıcı
// yönetici değilse.
var ErrNeedsAdmin = errors.New("bu Mac'te ağ ayarını değiştirmek için yönetici izni gerekiyor")

// StateDir boş değilse kayıtlar kullanıcının klasörü yerine burada tutulur.
// Yönetici yetkisiyle çalışan yardımcı, kaydını kullanıcının değiştiremeyeceği
// bir yerde tutmak için kullanır.
var StateDir string

// saved, açmadan önceki ayardır. Anahtar: macOS'ta ağ servisinin adı,
// Windows'ta sabit "inet".
type saved map[string]entry

type entry struct {
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`

	// macOS: HTTP ve HTTPS proxy. PAC okumayan programlar (Discord'un
	// kurucusu gibi) bunlara bakar.
	Web    *hostPort `json:"web,omitempty"`
	Secure *hostPort `json:"secure,omitempty"`
}

type hostPort struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server"`
	Port    string `json:"port"`
}

func statePath() (string, error) {
	dir := StateDir
	if dir == "" {
		conf, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(conf, "levi-dpi")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "onceki-proxy.json"), nil
}

func loadState() (saved, bool) {
	p, err := statePath()
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var s saved
	if json.Unmarshal(b, &s) != nil {
		return nil, false
	}
	return s, true
}

func saveState(s saved) error {
	p, err := statePath()
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(p, b, 0o644)
}

func clearState() {
	if p, err := statePath(); err == nil {
		os.Remove(p)
	}
}

// Enable, sistemin otomatik proxy adresini pacURL yapar. Önceki ayarı
// diske yazar; program beklenmedik biçimde kapansa bile Disable onu geri
// yükleyebilir.
func Enable(pacURL string) error {
	defer lock()()
	// Önceki çalıştırmadan kalmış bir kayıt varsa asıl eski ayar odur;
	// üzerine yazma.
	prev, had := loadState()
	cur, err := enable(pacURL)
	if err != nil {
		return err
	}
	if !had {
		prev = cur
	}
	return saveState(prev)
}

// Disable, Enable'dan önceki ayarı geri yükler. Kayıt yoksa bir şey yapmaz.
func Disable() error {
	defer lock()()
	return disable()
}

func disable() error {
	prev, ok := loadState()
	if !ok {
		return nil
	}
	if err := restore(prev); err != nil {
		return err
	}
	clearState()
	return nil
}

// Recover, geri yüklenmeyi bekleyen bir ayar varsa ve alive false dönerse
// (ayarı yapan program artık çalışmıyorsa) eski ayarı geri yükler. Kontrol
// ve geri yükleme kilit altında yapılır: o sırada açılan bir program kendi
// ayarını ancak geri yükleme bittikten sonra yazar. Geri yüklediyse true
// döner.
func Recover(alive func() bool) (bool, error) {
	defer lock()()
	return recoverWith(Active, alive, disable)
}

func recoverWith(active, alive func() bool, disable func() error) (bool, error) {
	if !active() || alive() {
		return false, nil
	}
	if err := disable(); err != nil {
		return false, err
	}
	return true, nil
}

// Reenable, levi-dpi açıkken kayıt silinmişse (ayar başka bir süreçte geri
// alınmışsa) ayarı baştan yapar ve true döner. Kayıt varsa bir şey yapmaz.
func Reenable(pacURL string) (bool, error) {
	defer lock()()
	return reenableWith(Active, func() error {
		cur, err := enable(pacURL)
		if err != nil {
			return err
		}
		return saveState(cur)
	})
}

func reenableWith(active func() bool, enable func() error) (bool, error) {
	if active() {
		return false, nil
	}
	if err := enable(); err != nil {
		return false, err
	}
	return true, nil
}

// Refresh, levi-dpi açıkken ayarı güncel tutar: Enable'dan sonra eklenen
// ağ servislerine (USB ile bağlanan iPhone, takılan bir Ethernet adaptörü
// gibi) de ayarı yapar ve onların eski ayarını kayda ekler; ayarı elle ya da
// başka bir programca değiştirilmiş servisleri yeniden ayarlar. Eklenen ve
// düzeltilen servislerin adlarını döner. Kayıt yoksa (levi-dpi açık değilse)
// bir şey yapmaz.
func Refresh(pacURL string) (added, fixed []string, err error) {
	defer lock()()
	prev, ok := loadState()
	if !ok {
		return nil, nil, nil
	}
	added, err = extend(prev, pacURL)
	if len(added) > 0 {
		if err2 := saveState(prev); err == nil {
			err = err2
		}
	}
	fixed, err2 := reapply(prev, pacURL)
	if err == nil {
		err = err2
	}
	return added, fixed, err
}

// extendWith, list'teki servislerden prev'de olmayanların eski ayarını
// okuyup prev'e ekler ve ayarı uygular.
func extendWith(prev saved, list []string, read func(string) (entry, error), apply func(string) error) ([]string, error) {
	var added []string
	var firstErr error
	for _, svc := range list {
		if _, ok := prev[svc]; ok {
			continue
		}
		e, err := read(svc)
		if err != nil {
			continue
		}
		// Ayar yarıda kalsa da eski hali kayıtta olsun ki geri yüklensin.
		prev[svc] = e
		if err := apply(svc); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		added = append(added, svc)
	}
	return added, firstErr
}

// Active, geri yüklenmeyi bekleyen bir ayar olup olmadığını söyler.
func Active() bool {
	_, ok := loadState()
	return ok
}
