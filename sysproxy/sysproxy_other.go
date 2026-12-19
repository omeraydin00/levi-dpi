//go:build !darwin && !windows

package sysproxy

import "errors"

var errUnsupported = errors.New("bu işletim sisteminde proxy ayarı elle yapılmalı")

func enable(string) (saved, error) { return nil, errUnsupported }

func restore(saved) error { return nil }

// Bu sistemde proxy ayarı tek ve ortak; eklenecek servis yok.
func extend(saved, string) ([]string, error) { return nil, nil }

func reapply(saved, string) ([]string, error) { return nil, nil }
