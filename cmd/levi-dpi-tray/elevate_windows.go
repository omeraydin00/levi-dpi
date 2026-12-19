//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const elevatedFlag = "--yonetici"

// relaunchAsAdmin, programı yönetici olarak yeniden başlatır. Windows onay
// penceresi açar; kullanıcı Hayır derse hata döner.
func relaunchAsAdmin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	args, _ := windows.UTF16PtrFromString(elevatedFlag)
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(exe))
	return windows.ShellExecute(0, verb, file, args, dir, windows.SW_SHOWNORMAL)
}

// shouldElevate, açılışta yönetici izni istenip istenmeyeceğini söyler.
// Yönetici olarak başlatılmış kopya bir daha sormaz.
func shouldElevate() bool {
	if windows.GetCurrentProcessToken().IsElevated() {
		return false
	}
	for _, a := range os.Args[1:] {
		if a == elevatedFlag {
			return false
		}
	}
	return true
}

func logDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "levi-dpi")
}

func openFile(path string) {
	exec.Command("notepad.exe", path).Start()
}

func openURL(url string) {
	exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}
