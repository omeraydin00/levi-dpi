package tunnel

import (
	"io"
	"os"
)

// Apple'ın utun aygıtları her paketin başına 4 baytlık bir adres ailesi
// başlığı koyar ve yazarken de aynısını bekler.
const (
	utunHeaderLen = 4
	afINET        = 2
	afINET6       = 30 // Darwin'deki değeri
)

// utun, başlığı okurken atar, yazarken ekler; üst katman yalın IP paketi
// görür.
type utun struct {
	rw   io.ReadWriteCloser
	rbuf []byte
}

func newUTUN(fd int) *utun {
	return &utun{rw: os.NewFile(uintptr(fd), "utun"), rbuf: make([]byte, 65535+utunHeaderLen)}
}

// Read yalnızca tek bir iş parçacığından çağrılır.
func (u *utun) Read(p []byte) (int, error) {
	for {
		n, err := u.rw.Read(u.rbuf)
		if err != nil {
			return 0, err
		}
		if n <= utunHeaderLen {
			continue
		}
		return copy(p, u.rbuf[utunHeaderLen:n]), nil
	}
}

func (u *utun) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	buf := make([]byte, utunHeaderLen+len(p))
	buf[3] = afINET
	if p[0]>>4 == 6 {
		buf[3] = afINET6
	}
	copy(buf[utunHeaderLen:], p)
	if _, err := u.rw.Write(buf); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (u *utun) Close() error { return u.rw.Close() }
