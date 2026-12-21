//go:build windows

package desktop

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// processNames, çalışan programların adlarıdır.
func processNames() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var names []string
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		names = append(names, windows.UTF16ToString(pe.ExeFile[:]))
	}
	return names
}

// leftoverTexts: Windows'ta duran bir GoodbyeDPI servisi bağlantılara
// dokunmaz; yalnızca çalışan araçlar söylenir.
func leftoverTexts() []string { return nil }
