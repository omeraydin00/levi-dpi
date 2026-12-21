package sysproxy

import (
	"fmt"
	"os"
)

// macOS ağ servislerini ve proxy ayarlarını bu dosyada tutar; ayar
// değişince dosya yeniden yazılır.
const prefsFile = "/Library/Preferences/SystemConfiguration/preferences.plist"

// Stamp, ağ ayarlarının şu anki halini gösteren kısa bir değerdir. Değer
// değişmediyse ayarlar da değişmemiştir; boşsa bilinmiyordur.
func Stamp() string {
	st, err := os.Stat(prefsFile)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d/%d", st.ModTime().UnixNano(), st.Size())
}
