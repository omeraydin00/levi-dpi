package desktop

// Yardımcı yalnızca Mac'te var.
type helperConn struct{}

func (*helperConn) close() error { return nil }
