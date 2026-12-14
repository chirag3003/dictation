//go:build !windows

package windesktop

import (
	"errors"
	"time"
)

type stubInsertOS struct{}

func newWin32InsertOS() winInsertOS               { return stubInsertOS{} }
func (stubInsertOS) foreground() FocusInfo        { return FocusInfo{} }
func (stubInsertOS) readClipboardText() (string, bool) { return "", false }
func (stubInsertOS) writeClipboard(string, string) error {
	return errors.New("windesktop: only supported on windows")
}
func (stubInsertOS) modifiersHeld() bool   { return false }
func (stubInsertOS) sendPaste(bool) error  { return errors.New("windesktop: only supported on windows") }
func (stubInsertOS) sleep(d time.Duration) { time.Sleep(d) }

