//go:build windows

package windesktop

import (
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
)

// FocusedApp inspects the current Windows foreground window, process name,
// terminal classification, and elevation state (UIPI).
func FocusedApp() FocusInfo {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return FocusInfo{}
	}
	info := FocusInfo{
		HasFocus: true,
		Title:    readWindowTitle(hwnd),
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return info
	}

	hProc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		// ACCESS_DENIED on PROCESS_QUERY_LIMITED_INFORMATION typically indicates
		// an elevated or protected process.
		if errors.Is(err, syscall.Errno(windows.ERROR_ACCESS_DENIED)) {
			info.Elevated = true
		}
		return info
	}
	defer windows.CloseHandle(hProc)

	var buf [windows.MAX_PATH]uint16
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(hProc, 0, &buf[0], &size); err == nil {
		info.AppID = normalizeExeName(windows.UTF16ToString(buf[:size]))
		info.IsTerminal, info.IsMintty = classifyTerminal(info.AppID)
	}

	info.Elevated = isProcessElevated(hProc)
	return info
}

func readWindowTitle(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	got, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if got == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:got])
}

func isProcessElevated(hProc windows.Handle) bool {
	var token windows.Token
	if err := windows.OpenProcessToken(hProc, windows.TOKEN_QUERY, &token); err != nil {
		// If we can query limited process info but cannot open its token due to
		// access denied, the target runs at a higher integrity level (elevated).
		return errors.Is(err, syscall.Errno(windows.ERROR_ACCESS_DENIED))
	}
	defer token.Close()
	return token.IsElevated()
}

