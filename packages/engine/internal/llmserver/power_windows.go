//go:build windows

package llmserver

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

var (
	kernel32Power           = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemPowerState = kernel32Power.NewProc("GetSystemPowerStatus")
)

// SystemOnACPower reports whether Windows is running on AC mains power.
// Unknown status (e.g. desktop without battery) counts as AC.
func SystemOnACPower() bool {
	if procGetSystemPowerState.Find() != nil {
		return true
	}
	var st systemPowerStatus
	r1, _, _ := procGetSystemPowerState.Call(uintptr(unsafe.Pointer(&st)))
	if r1 == 0 {
		return true
	}
	return st.ACLineStatus != 0
}

