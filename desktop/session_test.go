package desktop

import (
	"fmt"
	"net"
	"testing"
)

func TestStartPortInUse(t *testing.T) {
	// 1923'ü tut; zaten tutuluyorsa (çalışan levi-dpi) durum aynıdır.
	if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", DefaultPort)); err == nil {
		defer l.Close()
	}
	s, err := Start(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if p := s.Proxy.Port(); p == DefaultPort || p == 0 {
		t.Fatalf("port %d", p)
	}
	// Port elle verildiyse başka porta geçilmez.
	if s2, err := Start(Config{Port: DefaultPort}); err == nil {
		s2.Stop()
		t.Fatal("dolu port elle verilince hata beklenirdi")
	}
}
