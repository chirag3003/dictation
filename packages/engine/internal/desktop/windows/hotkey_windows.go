//go:build windows

package windesktop

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmQuit       = 0x0012
	llkhfInjected = 0x00000010
)

type kbdLLHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
)

var (
	activeHookMu      sync.RWMutex
	activeHookMatcher *hotkeyMatcher
)

// HookListener installs a Win32 WH_KEYBOARD_LL hook on a dedicated OS thread.
type HookListener struct {
	matcher  *hotkeyMatcher
	threadID uint32
	done     chan struct{}
	closeMu  sync.Once
}

// StartHotkeyHook installs the global keyboard hook for spec.
func StartHotkeyHook(spec string, cb HotkeyCallbacks) (*HookListener, error) {
	if spec == "" {
		spec = DefaultHotkey
	}
	chord, err := ParseAccelerator(spec)
	if err != nil {
		return nil, err
	}

	// Dispatch callbacks off the Win32 hook thread so the hook never blocks
	// Windows' input queue (Windows silently removes slow LL hooks).
	asyncCB := HotkeyCallbacks{
		OnDown: func() {
			if cb.OnDown != nil {
				go cb.OnDown()
			}
		},
		OnUp: func() {
			if cb.OnUp != nil {
				go cb.OnUp()
			}
		},
		OnCancel: func() {
			if cb.OnCancel != nil {
				go cb.OnCancel()
			}
		},
		IsListening: cb.IsListening,
	}

	m := newHotkeyMatcher(chord, asyncCB)
	l := &HookListener{
		matcher: m,
		done:    make(chan struct{}),
	}

	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(l.done)

		l.threadID = windows.GetCurrentThreadId()
		activeHookMu.Lock()
		activeHookMatcher = m
		activeHookMu.Unlock()

		cbPtr := windows.NewCallback(llKeyboardProc)
		hHook, _, callErr := procSetWindowsHookExW.Call(whKeyboardLL, cbPtr, 0, 0)
		if hHook == 0 {
			activeHookMu.Lock()
			if activeHookMatcher == m {
				activeHookMatcher = nil
			}
			activeHookMu.Unlock()
			ready <- fmt.Errorf("windesktop: SetWindowsHookExW: %w", callErr)
			return
		}
		ready <- nil

		var msg winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
		}

		_, _, _ = procUnhookWindowsHookEx.Call(hHook)
		activeHookMu.Lock()
		if activeHookMatcher == m {
			activeHookMatcher = nil
		}
		activeHookMu.Unlock()
	}()

	if err := <-ready; err != nil {
		return nil, err
	}
	return l, nil
}

// SetHotkey updates the bound accelerator without reinstalling the hook.
func (l *HookListener) SetHotkey(spec string) error {
	if spec == "" {
		spec = DefaultHotkey
	}
	chord, err := ParseAccelerator(spec)
	if err != nil {
		return err
	}
	l.matcher.setChord(chord)
	return nil
}

// Close uninstalls the keyboard hook and stops the message-pump thread.
func (l *HookListener) Close() {
	l.closeMu.Do(func() {
		if l.threadID != 0 {
			_, _, _ = procPostThreadMessageW.Call(uintptr(l.threadID), wmQuit, 0, 0)
		}
		<-l.done
	})
}

func llKeyboardProc(nCode int32, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && lParam != 0 {
		kb := (*kbdLLHookStruct)(unsafe.Pointer(lParam))
		// Ignore synthetic SendInput events (e.g. our own Ctrl+V paste).
		if kb.Flags&llkhfInjected == 0 {
			down := wParam == wmKeyDown || wParam == wmSysKeyDown
			up := wParam == wmKeyUp || wParam == wmSysKeyUp
			if down || up {
				activeHookMu.RLock()
				m := activeHookMatcher
				activeHookMu.RUnlock()
				if m != nil && m.handleKey(kb.VkCode, down) {
					return 1
				}
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

