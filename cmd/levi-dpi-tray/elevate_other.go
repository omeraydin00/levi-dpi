//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

func relaunchAsAdmin() error { return errors.New("yalnızca Windows") }

func shouldElevate() bool { return false }

func logDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "levi-dpi")
}

func openFile(path string) { exec.Command("open", path).Start() }

func openURL(url string) { exec.Command("open", url).Start() }
