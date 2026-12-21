//go:build !darwin

package sysproxy

// FixDeadDNS yalnızca Mac'te var; Windows'ta DNS ayarı yönetici izni ister.
func FixDeadDNS() ([]string, error) { return nil, nil }
