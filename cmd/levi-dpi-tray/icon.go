package main

import _ "embed"

// İkonlar `go run ./packaging/icon` ile üretilir.
var (
	//go:embed assets/tray-mac-on.png
	trayMacOn []byte
	//go:embed assets/tray-mac-off.png
	trayMacOff []byte
	//go:embed assets/tray-win-on.ico
	trayWinOn []byte
	//go:embed assets/tray-win-off.ico
	trayWinOff []byte
)
