//go:build unix

package core

import (
	"net"
	"syscall"
)

// sendOOB, verinin son baytını TCP "acil" baytı olarak işaretleyip yollar.
func sendOOB(tc *net.TCPConn, data []byte) error {
	rc, err := tc.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	err = rc.Write(func(fd uintptr) bool {
		serr = syscall.Sendto(int(fd), data, syscall.MSG_OOB, nil)
		return serr != syscall.EAGAIN && serr != syscall.EINTR
	})
	if err != nil {
		return err
	}
	return serr
}
