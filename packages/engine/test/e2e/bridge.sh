#!/bin/bash
# Smoke test for the Hub's JSON-RPC sidecar (dictation-hub-bridge, issue
# #41): start it and call every registered read method. The requests are
# the golden contract test's requests.jsonl, so methods added later are
# called here without touching this script (write methods are not in it).
#   dbus-run-session -- test/e2e/harness.sh test/e2e/bridge.sh
T=$(cd "$(dirname "$0")" && pwd)
. "$T/lib.sh"
W=$E2E_WORK

# The per-entry read methods (history.copy and history.copyTranscript) need
# the test service with one entry to read. The service gets a data home of
# its own — only the model files are reused from the real one — so the
# smoke never reads or writes the user's own History.
mkdir -p "$XDG_DATA_HOME/dictation/models"
for d in "$E2E_REAL_DATA_HOME"/dictation/models/*; do ln -s "$d" "$XDG_DATA_HOME/dictation/models/"; done
WAV=$E2E_REAL_DATA_HOME/dictation/models/sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25/test_wavs/0.wav
"$E2E_REPO/bin/dictationd" --test-wav "$WAV" > "$W/dictationd.log" 2>&1 &
for i in $(seq 300); do grep -q serving "$W/dictationd.log" && break; sleep 0.2; done
python3 - "$XDG_DATA_HOME/dictation/history.db" <<'PY'
import sqlite3, sys, time
db = sqlite3.connect(sys.argv[1])
# The entries table of internal/history, so the seed stands alone too.
db.execute("""CREATE TABLE IF NOT EXISTS entries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    time_ms INTEGER NOT NULL,
    text TEXT NOT NULL,
    model TEXT NOT NULL,
    latency_ms INTEGER NOT NULL,
    insertion_method TEXT NOT NULL,
    target_app TEXT NOT NULL,
    transcript TEXT NOT NULL DEFAULT '',
    style TEXT NOT NULL DEFAULT '',
    speech_cloud TEXT NOT NULL DEFAULT '',
    cleanup_cloud TEXT NOT NULL DEFAULT ''
)""")
db.execute(
    "INSERT INTO entries (time_ms, text, model, latency_ms, insertion_method, target_app, transcript)"
    " VALUES (?, ?, ?, ?, ?, ?, ?)",
    (int(time.time() * 1000), "Remember to renew the domain.", "test model", 640, "paste", "Notes",
     "remember to renew the domain"))
db.commit()
PY

REQ=$E2E_REPO/internal/bridge/testdata/contract/requests.jsonl
OUT=$W/bridge-out.jsonl

# Piping the requests in is the whole conversation: the sidecar answers
# one line each and exits cleanly when stdin closes (ADR 0008). stdin stays
# open a moment so the state watcher's first event (see below) is written.
{ cat "$REQ"; sleep 1; } | "$E2E_REPO/bin/dictation-hub-bridge" > "$OUT" 2> "$W/bridge.log"

n=$(grep -c . "$REQ")
check "bridge: one response per request" "$(grep -c '"id"' "$OUT")" "$n"
check "bridge: every method answered" "$(grep -c '"result"' "$OUT")" "$n"
# '"error":{' is a JSON-RPC error; a bare '"error"' also matches the
# error field of every model in models.list and models.cleanupList.
check "bridge: no errors" "$(grep -c '"error":{' "$OUT")" 0
check "bridge: state events are pushed" "$(grep -c '"method":"event"' "$OUT" || true)" 1

echo; grep -h "bridge:" "$W/bridge.log" | tail -3
exit $FAILS
