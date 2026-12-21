//go:build !darwin

package sysproxy

// Stamp, bu sistemde ayarların değişip değişmediği ucuzca anlaşılamadığı
// için boş döner; ayar her seferinde okunur.
func Stamp() string { return "" }
