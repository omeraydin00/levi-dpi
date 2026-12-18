//go:build windows

package divert

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WinDivert 2.2 arayüzü. Ayrıntı: https://reqrypt.org/windivert-doc.html
const (
	layerNetwork = 0

	flagSniff    = 0x0001
	flagRecvOnly = 0x0004

	shutdownRecv = 0x1
	shutdownBoth = 0x3
)

// address, WINDIVERT_ADDRESS yapısıdır (80 bayt). Bit alanları 8. bayttan
// başlayan 32 bitlik sözcüktedir: Layer(8) Event(8) Sniffed Outbound
// Loopback Impostor IPv6 IPChecksum TCPChecksum UDPChecksum Reserved1(8).
type address struct {
	Timestamp int64
	bits      uint32
	reserved2 uint32
	IfIdx     uint32
	SubIfIdx  uint32
	reserved3 [56]byte
}

const bitOutbound = 1 << 17

func (a *address) outbound() bool { return a.bits&bitOutbound != 0 }

func (a *address) setOutbound(v bool) {
	if v {
		a.bits |= bitOutbound
	} else {
		a.bits &^= bitOutbound
	}
}

func init() {
	if unsafe.Sizeof(address{}) != 80 {
		panic("divert: WINDIVERT_ADDRESS boyutu 80 değil")
	}
}

type winDivert struct {
	open, recv, send, shutdown, close, calc *windows.Proc
}

var (
	wdOnce sync.Once
	wd     *winDivert
	wdErr  error
)

// loadDLL, verilen klasördeki WinDivert.dll'i yükler. Sürücü (.sys) aynı
// klasörde olmalıdır.
func loadDLL(dir string) (*winDivert, error) {
	wdOnce.Do(func() {
		d, err := windows.LoadDLL(filepath.Join(dir, "WinDivert.dll"))
		if err != nil {
			wdErr = fmt.Errorf("WinDivert.dll yüklenemedi: %w", err)
			return
		}
		w := &winDivert{}
		for name, p := range map[string]**windows.Proc{
			"WinDivertOpen":                &w.open,
			"WinDivertRecv":                &w.recv,
			"WinDivertSend":                &w.send,
			"WinDivertShutdown":            &w.shutdown,
			"WinDivertClose":               &w.close,
			"WinDivertHelperCalcChecksums": &w.calc,
		} {
			if *p, err = d.FindProc(name); err != nil {
				wdErr = fmt.Errorf("WinDivert.dll: %w", err)
				return
			}
		}
		wd = w
	})
	return wd, wdErr
}

type handle struct {
	w *winDivert
	h uintptr
}

func (w *winDivert) openHandle(filter string, priority int16, flags uint64) (*handle, error) {
	f, err := windows.BytePtrFromString(filter)
	if err != nil {
		return nil, err
	}
	r, _, e := w.open.Call(uintptr(unsafe.Pointer(f)), layerNetwork, uintptr(priority), uintptr(flags))
	if windows.Handle(r) == windows.InvalidHandle {
		return nil, openError(e)
	}
	return &handle{w: w, h: r}, nil
}

func openError(e error) error {
	var errno windows.Errno
	if !errors.As(e, &errno) {
		return e
	}
	switch errno {
	case windows.ERROR_ACCESS_DENIED:
		return errors.New("yönetici izni gerekiyor")
	case windows.ERROR_FILE_NOT_FOUND:
		return errors.New("sürücü dosyası bulunamadı")
	case windows.ERROR_INVALID_PARAMETER:
		return errors.New("filtre geçersiz")
	case windows.ERROR_INVALID_IMAGE_HASH:
		return errors.New("Windows sürücünün imzasını kabul etmedi")
	case windows.ERROR_DRIVER_BLOCKED:
		return errors.New("sürücü bir güvenlik programı tarafından engellendi")
	case windows.EPT_S_NOT_REGISTERED:
		return errors.New("Windows Filtreleme Altyapısı (BFE) hizmeti çalışmıyor")
	}
	return fmt.Errorf("WinDivert açılamadı: %w", errno)
}

func (h *handle) recvPacket(buf []byte, addr *address) (int, error) {
	var n uint32
	r, _, e := h.w.recv.Call(h.h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(addr)))
	if r == 0 {
		return 0, e
	}
	return int(n), nil
}

// sendPacket, sağlama toplamlarını yeniden hesaplayıp paketi gönderir.
func (h *handle) sendPacket(pkt []byte, addr *address) error {
	h.w.calc.Call(uintptr(unsafe.Pointer(&pkt[0])), uintptr(len(pkt)), uintptr(unsafe.Pointer(addr)), 0)
	r, _, e := h.w.send.Call(h.h, uintptr(unsafe.Pointer(&pkt[0])), uintptr(len(pkt)), 0,
		uintptr(unsafe.Pointer(addr)))
	if r == 0 {
		return e
	}
	return nil
}

// stopRecv, yeni paket almayı durdurur; kuyruktakiler okunmaya devam eder.
func (h *handle) stopRecv() { h.w.shutdown.Call(h.h, shutdownRecv) }

func (h *handle) closeHandle() {
	h.w.shutdown.Call(h.h, shutdownBoth)
	h.w.close.Call(h.h)
}
