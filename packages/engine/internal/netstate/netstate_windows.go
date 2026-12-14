//go:build windows

package netstate

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wininet                  = windows.NewLazySystemDLL("wininet.dll")
	procInternetGetConnected = wininet.NewProc("InternetGetConnectedState")
)

// Windows reports whether the machine has network connectivity using
// WinINet's InternetGetConnectedState. If the DLL call cannot be loaded,
// it defaults to online so Cloud speech is never blocked by a probe error.
type Windows struct {
	// probe overrides the Win32 call in tests.
	probe func() (bool, error)
}

func (w Windows) Online() bool {
	if w.probe != nil {
		ok, err := w.probe()
		return err != nil || ok
	}
	if err := procInternetGetConnected.Find(); err != nil {
		return true
	}
	var flags uint32
	r1, _, _ := procInternetGetConnected.Call(uintptr(unsafe.Pointer(&flags)), 0)
	return r1 != 0
}

