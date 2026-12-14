//go:build windows

package windesktop

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfUnicodeText  = 13
	gmemMoveable   = 0x0002
	inputKeyboard  = 1
	keyeventfKeyUp = 0x0002
)

type keybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// winInput matches Win32 INPUT (40 bytes on amd64, 28 bytes on 386).
type winInput struct {
	Type uint32
	_    uint32
	Ki   keybdInput
	_    [8]byte // pad union to MOUSEINPUT size on 64-bit
}

var (
	kernel32Mem                = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc            = kernel32Mem.NewProc("GlobalAlloc")
	procGlobalLock             = kernel32Mem.NewProc("GlobalLock")
	procGlobalUnlock           = kernel32Mem.NewProc("GlobalUnlock")
	procGlobalFree             = kernel32Mem.NewProc("GlobalFree")
	procOpenClipboard          = user32.NewProc("OpenClipboard")
	procCloseClipboard         = user32.NewProc("CloseClipboard")
	procEmptyClipboard         = user32.NewProc("EmptyClipboard")
	procGetClipboardData       = user32.NewProc("GetClipboardData")
	procSetClipboardData       = user32.NewProc("SetClipboardData")
	procRegisterClipboardFmtW  = user32.NewProc("RegisterClipboardFormatW")
	procGetAsyncKeyState       = user32.NewProc("GetAsyncKeyState")
	procSendInput              = user32.NewProc("SendInput")
)

type win32InsertOS struct {
	cfHTML uint32
}

func newWin32InsertOS() winInsertOS {
	name, _ := windows.UTF16PtrFromString("HTML Format")
	fmtID, _, _ := procRegisterClipboardFmtW.Call(uintptr(unsafe.Pointer(name)))
	return &win32InsertOS{cfHTML: uint32(fmtID)}
}

func (w *win32InsertOS) foreground() FocusInfo { return FocusedApp() }

func (w *win32InsertOS) openClipboardWithRetry() error {
	for attempt := 0; attempt < 10; attempt++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("windesktop: OpenClipboard failed")
}

func (w *win32InsertOS) readClipboardText() (string, bool) {
	if err := w.openClipboardWithRetry(); err != nil {
		return "", false
	}
	defer procCloseClipboard.Call()

	hMem, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		return "", false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return "", false
	}
	defer procGlobalUnlock.Call(hMem)
	return windows.UTF16PtrToString((*uint16)(unsafe.Pointer(ptr))), true
}

func (w *win32InsertOS) writeClipboard(text, html string) error {
	if err := w.openClipboardWithRetry(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	_, _, _ = procEmptyClipboard.Call()

	utf16, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	if err := setClipboardBytes(cfUnicodeText, unsafe.Slice((*byte)(unsafe.Pointer(&utf16[0])), len(utf16)*2)); err != nil {
		return err
	}
	if html != "" && w.cfHTML != 0 {
		cfPayload := append([]byte(formatCFHTML(html)), 0)
		_ = setClipboardBytes(uintptr(w.cfHTML), cfPayload)
	}
	return nil
}

func setClipboardBytes(format uintptr, data []byte) error {
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if hMem == 0 {
		return fmt.Errorf("windesktop: GlobalAlloc: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return fmt.Errorf("windesktop: GlobalLock: %w", err)
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), len(data))
	copy(dst, data)
	_, _, _ = procGlobalUnlock.Call(hMem)

	r, _, err := procSetClipboardData.Call(format, hMem)
	if r == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return fmt.Errorf("windesktop: SetClipboardData: %w", err)
	}
	return nil
}

func (w *win32InsertOS) modifiersHeld() bool {
	for _, vk := range []uint32{vkLControl, vkRControl, vkLMenu, vkRMenu, vkLShift, vkRShift, vkLWin, vkRWin} {
		st, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
		if st&0x8000 != 0 {
			return true
		}
	}
	return false
}

func (w *win32InsertOS) sendPaste(useShiftInsert bool) error {
	var modVK, keyVK uint16
	if useShiftInsert {
		modVK, keyVK = uint16(vkShift), uint16(vkInsert)
	} else {
		modVK, keyVK = uint16(vkControl), uint16(vkV)
	}
	inputs := [4]winInput{
		{Type: inputKeyboard, Ki: keybdInput{WVk: modVK}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: keyVK}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: keyVK, DwFlags: keyeventfKeyUp}},
		{Type: inputKeyboard, Ki: keybdInput{WVk: modVK, DwFlags: keyeventfKeyUp}},
	}
	sent, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if sent != uintptr(len(inputs)) {
		return fmt.Errorf("windesktop: SendInput sent %d/%d: %w", sent, len(inputs), err)
	}
	return nil
}

func (w *win32InsertOS) sleep(d time.Duration) { time.Sleep(d) }

