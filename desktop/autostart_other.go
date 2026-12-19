//go:build !darwin && !windows

package desktop

import "errors"

// Autostart, bu sistemde desteklenmez.
func Autostart() bool { return false }

// SetAutostart, bu sistemde desteklenmez.
func SetAutostart(string, bool) error { return errors.New("bu sistemde açılışta başlatma yok") }
