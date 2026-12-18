//go:build windows

package core

import (
	"net"
	"syscall"
)

const msgOOB = 0x1

// sendOOB, verinin son baytını TCP "acil" baytı olarak işaretleyip yollar.
func sendOOB(tc *net.TCPConn, data []byte) error {
	rc, err := tc.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	err = rc.Write(func(fd uintptr) bool {
		var sent uint32
		buf := syscall.WSABuf{Len: uint32(len(data)), Buf: &data[0]}
		serr = syscall.WSASend(syscall.Handle(fd), &buf, 1, &sent, msgOOB, nil, nil)
		return true
	})
	if err != nil {
		return err
	}
	return serr
}
