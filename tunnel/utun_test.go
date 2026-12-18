package tunnel

import (
	"bytes"
	"io"
	"net"
	"testing"
)

type pipeRWC struct {
	io.Reader
	io.Writer
}

func (pipeRWC) Close() error { return nil }

func TestUTUNHeader(t *testing.T) {
	v4 := []byte{0x45, 0, 0, 20, 1, 2, 3, 4}
	v6 := []byte{0x60, 0, 0, 0, 9, 9}

	// Yazma: paketin önüne doğru adres ailesi gelmeli.
	var out bytes.Buffer
	u := &utun{rw: pipeRWC{Reader: &bytes.Buffer{}, Writer: &out}, rbuf: make([]byte, 2048)}
	if n, err := u.Write(v4); err != nil || n != len(v4) {
		t.Fatalf("Write: %d, %v", n, err)
	}
	if want := append([]byte{0, 0, 0, afINET}, v4...); !bytes.Equal(out.Bytes(), want) {
		t.Errorf("IPv4 çıktısı %v, beklenen %v", out.Bytes(), want)
	}
	out.Reset()
	u.Write(v6)
	if want := append([]byte{0, 0, 0, afINET6}, v6...); !bytes.Equal(out.Bytes(), want) {
		t.Errorf("IPv6 çıktısı %v, beklenen %v", out.Bytes(), want)
	}

	// Okuma: başlık atılmalı, paket sınırı korunmalı.
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	u = &utun{rw: a, rbuf: make([]byte, 2048)}
	go func() {
		b.Write([]byte{0, 0, 0, afINET}) // yalnızca başlık: atlanmalı
		b.Write(append([]byte{0, 0, 0, afINET}, v4...))
	}()
	p := make([]byte, 1500)
	n, err := u.Read(p)
	if err != nil || !bytes.Equal(p[:n], v4) {
		t.Errorf("Read: %v, %v; beklenen %v", p[:n], err, v4)
	}
}
