package desktop

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"levi-dpi/sysproxy"
)

// Sistem ayarını yapan oturumun portu bu dosyada durur. Program çökerse
// Recover hangi porta bakacağını buradan öğrenir.
func portFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "levi-dpi", "oturum-portu"), nil
}

func savePort(port int) {
	if p, err := portFile(); err == nil {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(strconv.Itoa(port)), 0o644)
	}
}

func clearPort() {
	if p, err := portFile(); err == nil {
		os.Remove(p)
	}
}

func savedPort() int {
	p, err := portFile()
	if err != nil {
		return DefaultPort
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return DefaultPort
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 || n > 65535 {
		return DefaultPort
	}
	return n
}

func listening(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Recover, levi-dpi kapanmadan çöktüyse ya da zorla kapatıldıysa geride
// kalan sistem proxy ayarını geri alır. Ayarı yapan süreç hâlâ açıksa
// (oturum kilidini tutuyorsa ya da port cevap veriyorsa) ya da geri
// alınacak ayar yoksa bir şey yapmaz. Ayarı geri aldıysa true döner.
//
// Port dosyası burada silinmez: kilit bırakıldıktan sonra açılan bir
// oturumun yazdığı dosyayı silebilir. Dosya yalnızca geri yüklenecek ayar
// varken okunur, eski kalması zararsızdır.
func Recover() (bool, error) {
	return sysproxy.Recover(func() bool { return ownerAlive() || listening(savedPort()) })
}
