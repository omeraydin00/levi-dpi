//go:build !windows

package main

func acquireSingle() (release func(), ok bool) { return func() {}, true }

func showAlreadyRunning() {}
