//go:build !windows

package main

import "errors"

func setupCommand([]string) (code int, ok bool) { return 0, false }

func installed() bool { return false }

func setAutostart(bool) error { return errors.New("yalnızca Windows") }

func onQuitRequest(func()) {}
