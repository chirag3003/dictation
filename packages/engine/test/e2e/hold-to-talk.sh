#!/bin/bash
# End-to-end Hold-to-talk test in a headless GNOME Shell:
#   dbus-run-session -- test/e2e/harness.sh test/e2e/hold-to-talk.sh
# Needs the default model installed (dictation models pull) and bin/dictationd
# built. A WAV from the model package stands in for the mic.
T=$(cd "$(dirname "$0")" && pwd)
. "$T/lib.sh"
W=$E2E_WORK

# Service down: the hotkey must not break the extension.
hold 0.3 z; sleep 0.5
check "service down: no JS errors" "$(js_errors)" 0
check "service down: extension still active" "$(gnome-extensions info dictation@chirag3003.github.io | grep -c 'State: ACTIVE')" 1

start_service

# GTK 4 text field, both release orders.
gjs "$T/insertion-target.js" $W/out.txt > /dev/null 2>&1 &
TPID=$!
wait_focus insertion-target
hold 7.2 z; sleep 1.5
check "GTK field, Z released first" "$(cat $W/out.txt)" "$TEXT0"
hold 7.2 Super; sleep 1.5
check "GTK field, Super released first" "$(cat $W/out.txt)" "$TEXT0$TEXT0"
kill $TPID

# GNOME Text Editor: save with Ctrl+S and read the file back.
if command -v gnome-text-editor >/dev/null; then
  : > $W/gte.txt
  gnome-text-editor --standalone $W/gte.txt > /dev/null 2>&1 &
  GPID=$!
  wait_focus gte.txt; sleep 1
  hold 7.2 z; sleep 1.5
  key Control_L press; key s press; key s release; key Control_L release; sleep 1
  check "GNOME Text Editor" "$(cat $W/gte.txt)" "$TEXT0"
  kill $GPID
fi
# Taps pair up into Hands-free start/stop, so an even number must leave the
# service idle (a release overtaking its press would not).
for i in 1 2 3 4; do hold 0.01 z; done; sleep 1
check "pairs of quick taps leave the service idle" "$(gdbus call --session --dest io.github.chirag3003.Dictation --object-path /io/github/chirag3003/Dictation --method io.github.chirag3003.Dictation1.GetState)" "('idle',)"
kill $DPID

echo; grep -h "Dictation: inserted" $W/shell.log | sed 's/.*Dictation: /extension: /'
grep -h "^dictation " $W/dictationd.log | sed 's/^/service:   /'
exit $FAILS
