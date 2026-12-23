//go:build !darwin

package desktop

import "levi-dpi/sysproxy"

func dialHelper(int, func(string, ...any)) (*helperConn, error) {
	return nil, sysproxy.ErrNeedsAdmin
}
