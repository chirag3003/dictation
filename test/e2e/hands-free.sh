#!/bin/bash
# End-to-end Hands-free, cancel and Overlay test in a headless GNOME Shell:
#   dbus-run-session -- test/e2e/harness.sh test/e2e/hands-free.sh
# Needs the default model installed and bin/dictationd built.
T=$(cd "$(dirname "$0")" && pwd)
. "$T/lib.sh"
W=$E2E_WORK

# Service down: a press says so in the Overlay.
hold 0.01 z; sleep 0.3
check "service down: Overlay says so" "$(overlay_part status text)" "Dictation service is not running"
check "service down: no JS errors" "$(js_errors)" 0

start_service
gjs "$T/insertion-target.js" $W/out.txt > /dev/null 2>&1 &
TPID=$!
wait_focus insertion-target; sleep 3 # let the error message go

# Hands-free: tap, speak, tap.
check "Overlay hidden before a Dictation" "$(overlay visible)" false
hold 0.01 z; sleep 3
check "tap: still listening after release" "$(service_state)" "('listening',)"
check "Overlay shown while listening" "$(overlay visible)" true
check "Overlay state" "$(overlay_part status text)" "Listening"
check "Overlay shows Live text" "$(val "$OV(global.stage,'dictation-overlay-live').text.length > 10")" true
check "Overlay waveform moves" "$(val "$OV(global.stage,'dictation-overlay').get_children()[0].get_children()[2].get_children().some(b => b.height > 4)")" true
check "Overlay is not reactive" "$(overlay reactive)" false
check "Overlay does not take key focus" "$(val "!global.stage.key_focus || !$OV(global.stage,'dictation-overlay').contains(global.stage.key_focus)")" true
check "focus stays on the target" "$(val 'global.display.focus_window?.title')" insertion-target
check "Overlay on the focused window's monitor" "$(val "(() => { const a=$OV(global.stage,'dictation-overlay'), m=global.display.get_monitor_geometry(global.display.focus_window.get_monitor()); return a.x >= m.x && a.x + a.width <= m.x + m.width && a.y + a.height <= m.y + m.height && a.y > m.y + m.height / 2; })()")" true
sleep 4.5
hold 0.01 z; sleep 1.5
check "second tap stops and inserts" "$(cat $W/out.txt)" "$TEXT0"
check "Overlay hidden after the Dictation" "$(overlay visible)" false

# Esc cancels a Hands-free Dictation: nothing inserted.
hold 0.01 z; sleep 2
key Escape press; key Escape release; sleep 1
check "Esc: service idle" "$(service_state)" "('idle',)"
check "Esc: nothing inserted" "$(cat $W/out.txt)" "$TEXT0"
check "Esc: Overlay hidden" "$(overlay visible)" false
check "Esc: no longer grabbed when idle" "$(val "Main.extensionManager.lookup('dictation@chirag3003.github.io').stateObj._cancelActions.length")" 0

# Esc during Hold-to-talk: the release afterwards inserts nothing.
key Super_L press; sleep 0.05; key z press; sleep 1.5
key Escape press; key Escape release; sleep 0.3
key z release; key Super_L release; sleep 1
check "Esc while holding: nothing inserted" "$(cat $W/out.txt)" "$TEXT0"
check "Esc while holding: service idle" "$(service_state)" "('idle',)"

# The Overlay follows the focused window to the second monitor.
ev "global.display.focus_window.move_to_monitor(1)" >/dev/null; sleep 0.5
hold 0.01 z; sleep 0.5
check "Overlay on the second monitor" "$(val "(() => { const a=$OV(global.stage,'dictation-overlay'), m=global.display.get_monitor_geometry(1); return a.x >= m.x && a.x + a.width <= m.x + m.width; })()")" true
key Escape press; key Escape release; sleep 0.5

kill $TPID $DPID
echo; grep -h "Dictation: inserted" $W/shell.log | sed 's/.*Dictation: /extension: /'
exit $FAILS
