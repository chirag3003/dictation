#!/bin/bash
# End-to-end Hold-to-talk test in a headless GNOME Shell:
#   dbus-run-session -- test/e2e/harness.sh test/e2e/hold-to-talk.sh
# Needs the default model installed (dictation models pull) and bin/dictationd
# built. A WAV from the model package stands in for the mic.
T=$(cd "$(dirname "$0")" && pwd)
. "$T/lib.sh"
W=$E2E_WORK
MODEL=$E2E_REAL_DATA_HOME/dictation/models/sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25
TEXT0="After early nightfall, the yellow lamps would light up here and there the squalid quarter of the brothels"

# Service down: the hotkey must not break the extension.
hold 0.3 z; sleep 0.5
check "service down: no JS errors" "$(grep -c 'JS ERROR' $W/shell.log)" 0
check "service down: extension still active" "$(gnome-extensions info dictation@chirag3003.github.io | grep -c 'State: ACTIVE')" 1

# Start the service with the test WAV as its mic; a cold mic replays it on
# every Dictation.
mkdir -p $W/cfg/dictation; echo "warm_mic_seconds = 0" > $W/cfg/dictation/config.toml
XDG_DATA_HOME=$E2E_REAL_DATA_HOME XDG_CONFIG_HOME=$W/cfg "$E2E_REPO/bin/dictationd" --test-wav "$MODEL/test_wavs/0.wav" > $W/dictationd.log 2>&1 &
DPID=$!
for i in $(seq 300); do grep -q serving $W/dictationd.log && break; sleep 0.2; done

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
# A quick tap must not leave the service listening (release overtaking
# press would).
for i in 1 2 3 4 5; do hold 0.01 z; done; sleep 1
check "quick taps leave the service idle" "$(gdbus call --session --dest io.github.chirag3003.Dictation --object-path /io/github/chirag3003/Dictation --method io.github.chirag3003.Dictation1.GetState)" "('idle',)"
kill $DPID

echo; grep -h "Dictation: inserted" $W/shell.log | sed 's/.*Dictation: /extension: /'
grep -h "^dictation " $W/dictationd.log | sed 's/^/service:   /'
exit $FAILS
