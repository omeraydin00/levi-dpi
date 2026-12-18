//go:build !darwin && !windows

package sysproxy

import "errors"

var errUnsupported = errors.New("bu işletim sisteminde proxy ayarı elle yapılmalı")

func enable(string) (saved, error) { return nil, errUnsupported }

func restore(saved) error { return nil }
