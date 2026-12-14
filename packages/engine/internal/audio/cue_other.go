//go:build !windows

package audio

// PlayCue is a no-op on non-Windows platforms (Linux plays sound cues in the
// GNOME Shell extension).
func PlayCue(bool) {}

