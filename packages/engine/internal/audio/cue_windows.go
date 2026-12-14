//go:build windows

package audio

import (
	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	procBeep = kernel32.NewProc("Beep")
)

// PlayCue plays a brief non-blocking start or stop audio cue on Windows.
func PlayCue(start bool) {
	go func() {
		if procBeep.Find() != nil {
			return
		}
		if start {
			_, _, _ = procBeep.Call(880, 45)
		} else {
			_, _, _ = procBeep.Call(660, 45)
		}
	}()
}

