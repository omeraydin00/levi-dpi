//go:build windows

package sysproxy

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const (
	inetKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	inetID  = "inet"

	internetOptionRefresh         = 37
	internetOptionSettingsChanged = 39
)

// notify, açık programlara proxy ayarının değiştiğini bildirir.
func notify() {
	wininet := syscall.NewLazyDLL("wininet.dll")
	set := wininet.NewProc("InternetSetOptionW")
	set.Call(0, internetOptionSettingsChanged, 0, 0)
	set.Call(0, internetOptionRefresh, 0, 0)
}

func enable(pacURL string) (saved, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	old, _, err := k.GetStringValue("AutoConfigURL")
	prev := saved{inetID: sanitize(entry{URL: old, Enabled: err == nil && old != ""}, deadChecker(pacURL))}
	if err := k.SetStringValue("AutoConfigURL", pacURL); err != nil {
		return nil, err
	}
	notify()
	return prev, nil
}

func restore(prev saved) error {
	e, ok := prev[inetID]
	if !ok {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if e.URL != "" && e.Enabled {
		err = k.SetStringValue("AutoConfigURL", e.URL)
	} else {
		err = k.DeleteValue("AutoConfigURL")
		if errors.Is(err, registry.ErrNotExist) {
			err = nil
		}
	}
	notify()
	return err
}

// Bu sistemde proxy ayarı tek ve ortak; eklenecek servis yok.
func extend(saved, string) ([]string, error) { return nil, nil }

// reapply, otomatik proxy adresi başka bir şeye çevrildiyse geri yazar.
func reapply(_ saved, pacURL string) ([]string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	if cur, _, err := k.GetStringValue("AutoConfigURL"); err == nil && cur == pacURL {
		return nil, nil
	}
	if err := k.SetStringValue("AutoConfigURL", pacURL); err != nil {
		return nil, err
	}
	notify()
	return []string{inetID}, nil
}
