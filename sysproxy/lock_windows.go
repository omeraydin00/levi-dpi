package sysproxy

// Windows'ta arka plan temizleyicisi yok; kilide gerek yok.
func lock() func() { return func() {} }
