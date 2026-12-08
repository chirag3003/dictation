#!/bin/bash
# End-to-end Insertion test in a headless GNOME Shell: commit where it
# works, clipboard plus paste elsewhere (Ctrl+Shift+V in terminals), and
# clipboard-only with nothing focused.
#   dbus-run-session -- test/e2e/harness.sh test/e2e/insertion.sh
# Needs the default model installed and bin/dictationd built. Apps that are
# not installed are skipped. Apps run one at a time; E2E_APPS picks some,
# e.g. E2E_APPS="gtk chrome".
T=$(cd "$(dirname "$0")" && pwd)
. "$T/lib.sh"
W=$E2E_WORK
APPS=${E2E_APPS:-gtk terminal chrome firefox vscode none}
want() { [[ " $APPS " == *" $1 "* ]]; }
start_service
dictate() { hold 7.2 z; sleep 1.5; }
PAGE="data:text/html,<title>browser-target</title><textarea autofocus style='width:95vw;height:90vh'></textarea>"

# GTK without input-method support: paste, and the old clipboard comes back.
if want gtk; then
  set_clipboard "ORIGINAL"
  app_start env GTK_IM_MODULE=gtk-im-context-simple gjs "$T/insertion-target.js" $W/gtk.txt
  wait_focus insertion-target
  dictate
  check "GTK without IM: text pasted" "$(cat $W/gtk.txt)" "$TEXT0"
  check "GTK without IM: method" "$(last_insertion)" "paste into io.github.test.InsertionTarget"
  check "GTK without IM: clipboard restored" "$(clipboard)" "ORIGINAL"
  app_stop
fi

# Terminals. Ptyxis can't spawn its shell on the harness's private session
# bus, so only its detection is checked; text goes into Ghostty, running
# cat, which writes the file once Return and Ctrl+D arrive.
if want terminal && command -v ptyxis >/dev/null; then
  app_start ptyxis -s
  wait_class ptyxis; sleep 1
  check "Ptyxis is reported as a terminal" "$(gdbus call --session --dest io.github.chirag3003.Dictation.Shell --object-path /io/github/chirag3003/Dictation/Shell --method io.github.chirag3003.Dictation.Shell1.GetFocusedApp)" "('org.gnome.Ptyxis', 'org.gnome.Ptyxis', true)"
  app_stop
fi
if want terminal && command -v ghostty >/dev/null; then
  app_start ghostty --gtk-single-instance=false -e /bin/sh -c "cat > $W/term.txt"
  wait_class ghostty; sleep 1
  dictate
  combo Return; combo Control_L d; sleep 0.5
  check "Ghostty" "$(cat $W/term.txt)" "$TEXT0"
  echo "     ($(last_insertion))"
  app_stop

  # Without input-method support a terminal gets Ctrl+Shift+V (a plain
  # Ctrl+V would type a literal ^V).
  app_start env GTK_IM_MODULE=gtk-im-context-simple ghostty --gtk-single-instance=false -e /bin/sh -c "cat > $W/term2.txt"
  wait_class ghostty; sleep 1
  dictate
  combo Return; combo Control_L d; sleep 0.5
  check "terminal without IM: Ctrl+Shift+V" "$(cat $W/term2.txt)" "$TEXT0"
  check "terminal without IM: method" "$(last_insertion)" "paste into com.mitchellh.ghostty"
  app_stop
fi

# Chrome (Chromium): no IME on Wayland unless enabled, so paste.
if want chrome && command -v google-chrome >/dev/null; then
  app_start google-chrome --user-data-dir=$W/chrome --no-first-run --no-default-browser-check \
    --password-store=basic --ozone-platform=wayland --app="$PAGE"
  if wait_focus browser-target; then
    sleep 2
    dictate
    check "Chrome" "$(selected_text)" "$TEXT0"
    echo "     ($(last_insertion))"
  else
    echo "SKIP Chrome: no window"
  fi
  app_stop
fi

# Firefox: input-method commit on Wayland.
if want firefox && command -v firefox >/dev/null; then
  mkdir -p $W/ff
  cat > $W/ff/user.js <<'PREFS'
user_pref("browser.aboutwelcome.enabled", false);
user_pref("browser.shell.checkDefaultBrowser", false);
user_pref("datareporting.policy.dataSubmissionEnabled", false);
user_pref("toolkit.telemetry.reportingpolicy.firstRun", false);
user_pref("browser.startup.homepage_override.mstone", "ignore");
PREFS
  app_start env MOZ_ENABLE_WAYLAND=1 firefox --no-remote --profile $W/ff --new-window "$PAGE"
  if wait_focus browser-target; then
    sleep 2
    dictate
    check "Firefox" "$(selected_text)" "$TEXT0"
    echo "     ($(last_insertion))"
  else
    echo "SKIP Firefox: no window"; head -5 $W/app.log
  fi
  app_stop
fi

# VS Code (Electron): save with Ctrl+S and read the file back.
if want vscode && command -v code >/dev/null; then
  : > $W/vscode.txt
  mkdir -p $W/code/User
  echo '{"workbench.startupEditor": "none", "chat.disableAIFeatures": true}' > $W/code/User/settings.json
  app_start code --user-data-dir $W/code --extensions-dir $W/code-ext --disable-extensions \
    --disable-workspace-trust --password-store=basic --ozone-platform=wayland --new-window --wait $W/vscode.txt
  if wait_focus vscode.txt; then
    sleep 3
    combo Escape; sleep 0.5 # the first-run sign-in dialog
    dictate
    combo Control_L s; sleep 1
    check "VS Code" "$(cat $W/vscode.txt)" "$TEXT0"
    echo "     ($(last_insertion))"
  else
    echo "SKIP VS Code: no window"
  fi
  app_stop
fi

# Nothing focused: the text stays on the clipboard and the Overlay says so.
if want none; then
  for i in $(seq 25); do [ "$(val 'global.display.focus_window')" = null ] && break; sleep 0.2; done
  dictate
  check "nothing focused: method" "$(last_insertion)" "clipboard-only into nothing focused"
  check "nothing focused: Overlay says so" "$(overlay_part status text)" "Copied: press Ctrl+V"
  check "nothing focused: text on the clipboard" "$(clipboard)" "$TEXT0"
fi
check "no JS errors" "$(js_errors)" 0

kill $DPID
echo; grep -h "Dictation: inserted" $W/shell.log | sed 's/.*Dictation: /extension: /'
exit $FAILS
