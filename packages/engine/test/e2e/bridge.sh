#!/bin/bash
# Smoke test for the Hub's JSON-RPC sidecar (dictation-hub-bridge, issue
# #41): start it and call every registered read method. The requests are
# the golden contract test's requests.jsonl, so methods added later are
# called here without touching this script (write methods are not in it).
#   dbus-run-session -- test/e2e/harness.sh test/e2e/bridge.sh
T=$(cd "$(dirname "$0")" && pwd)
. "$T/lib.sh"
W=$E2E_WORK

REQ=$E2E_REPO/internal/bridge/testdata/contract/requests.jsonl
OUT=$W/bridge-out.jsonl

# Piping the requests in is the whole conversation: the sidecar answers
# one line each and exits cleanly when stdin closes (ADR 0008). stdin stays
# open a moment so the state watcher's first event (see below) is written.
{ cat "$REQ"; sleep 1; } | "$E2E_REPO/bin/dictation-hub-bridge" > "$OUT" 2> "$W/bridge.log"

n=$(grep -c . "$REQ")
check "bridge: one response per request" "$(grep -c '"id"' "$OUT")" "$n"
check "bridge: every method answered" "$(grep -c '"result"' "$OUT")" "$n"
check "bridge: no errors" "$(grep -c '"error"' "$OUT")" 0
check "bridge: state events are pushed" "$(grep -c '"method":"event"' "$OUT" || true)" 1

echo; grep -h "bridge:" "$W/bridge.log" | tail -3
exit $FAILS
