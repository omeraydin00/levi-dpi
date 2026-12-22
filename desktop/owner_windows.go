package desktop

// Windows'ta arka planda temizleyici yok; tepsi uygulaması açılışta porta
// bakar.
func holdOwner() func() { return func() {} }

func ownerAlive() bool { return false }
