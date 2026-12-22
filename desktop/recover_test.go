package desktop

import (
	"net"
	"testing"
)

func TestSavedPort(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if p := savedPort(); p != DefaultPort {
		t.Fatalf("dosya yokken %d, beklenen %d", p, DefaultPort)
	}
	savePort(4321)
	if p := savedPort(); p != 4321 {
		t.Fatalf("kayıtlı port %d", p)
	}
	clearPort()
	if p := savedPort(); p != DefaultPort {
		t.Fatalf("silindikten sonra %d", p)
	}
}

func TestListening(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if !listening(port) {
		t.Fatal("açık port kapalı göründü")
	}
	ln.Close()
	if listening(port) {
		t.Fatal("kapalı port açık göründü")
	}
}
