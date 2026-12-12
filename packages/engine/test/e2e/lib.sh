# Helpers for driving the headless shell.
ev() { gdbus call --session --dest org.gnome.Shell --object-path /org/gnome/Shell --method org.gnome.Shell.Eval "$1"; }

# key <Clutter keyval name> <press|release>, through a virtual keyboard.
key() {
  local state=RELEASED; [ "$2" = press ] && state=PRESSED
  ev "const C=imports.gi.Clutter, G=imports.gi.GLib; if(!global._vk) global._vk=C.get_default_backend().get_default_seat().create_virtual_device(C.InputDeviceType.KEYBOARD_DEVICE); global._vk.notify_keyval(G.get_monotonic_time(), C.KEY_$1, C.KeyState.$state); 'ok'" >/dev/null
}

wait_focus() { # wait_focus <title substring>
  for i in $(seq 50); do ev 'String(global.display.focus_window?.title)' | grep -q "$1" && return 0; sleep 0.2; done
  return 1
}

# hold <seconds> <z|Super>: hold Super+Z, then release with the given key first.
hold() {
  key Super_L press; sleep 0.05; key z press; sleep "$1"
  if [ "$2" = z ]; then key z release; sleep 0.05; key Super_L release
  else key Super_L release; sleep 0.05; key z release; fi
}

FAILS=0
check() { # check <name> <got> <want>
  if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1"; echo "  got:  $2"; echo "  want: $3"; FAILS=$((FAILS+1)); fi
}

# Errors from our extension in the shell log.
js_errors() { grep -c -E 'JS ERROR|Extension dictation@.*(Error|error)' "$E2E_WORK/shell.log"; }

# val <js>: the string value of a JS expression evaluated in the Shell.
val() { ev "String($1)" | sed -E "s/^\(true, '(.*)'\)$/\1/; s/^\"(.*)\"$/\1/"; }

# The Overlay's actors, by name.
OV='((function f(a,n){if(a.name===n)return a;for(const c of a.get_children()){const r=f(c,n);if(r)return r}return null}))'
overlay() { val "$OV(global.stage,'dictation-overlay')?.$1"; }
overlay_part() { val "$OV(global.stage,'dictation-overlay-$1')?.$2"; }

# The clipboard's text, read asynchronously through the Shell.
clipboard() {
  ev "global._clip=null; imports.gi.St.Clipboard.get_default().get_text(imports.gi.St.ClipboardType.CLIPBOARD,(c,t)=>{global._clip=t})" >/dev/null
  sleep 0.3; val "global._clip"
}
set_clipboard() { ev "imports.gi.St.Clipboard.get_default().set_text(imports.gi.St.ClipboardType.CLIPBOARD,'$1')" >/dev/null; }

service_state() { gdbus call --session --dest io.github.chirag3003.Dictation --object-path /io/github/chirag3003/Dictation --method io.github.chirag3003.Dictation1.GetState; }

# start_service: dictationd with the test WAV as its mic; a cold mic replays
# it on every Dictation.
start_service() {
  local model=$E2E_REAL_DATA_HOME/dictation/models/sherpa-onnx-nemotron-speech-streaming-en-0.6b-560ms-int8-2026-04-25
  mkdir -p $E2E_WORK/cfg/dictation; echo "warm_mic_seconds = 0" > $E2E_WORK/cfg/dictation/config.toml
  XDG_DATA_HOME=$E2E_REAL_DATA_HOME XDG_CONFIG_HOME=$E2E_WORK/cfg "$E2E_REPO/bin/dictationd" --test-wav "$model/test_wavs/0.wav" > $E2E_WORK/dictationd.log 2>&1 &
  DPID=$!
  for i in $(seq 300); do grep -q serving $E2E_WORK/dictationd.log && break; sleep 0.2; done
}
TEXT0="After early nightfall, the yellow lamps would light up here and there the squalid quarter of the brothels"

# combo <keyval>...: press the keys in order, release them in reverse.
combo() {
  local k; for k in "$@"; do key $k press; done
  for ((i=$#; i>0; i--)); do key ${!i} release; done
}

# wait_class <WM_CLASS substring>: wait for a window of that class to have focus.
wait_class() {
  for i in $(seq 100); do ev 'String(global.display.focus_window?.get_wm_class())' | grep -qi "$1" && return 0; sleep 0.2; done
  return 1
}

# The method and target of the last Insertion, e.g. "paste into org.gnome.Ptyxis".
last_insertion() { grep "Dictation: inserted" "$E2E_WORK/shell.log" | tail -1 | sed -E 's/.* via (.*) into ([^,]*).*/\1 into \2/'; }

# selected_text: select all in the focused field and copy it, then read the
# clipboard.
selected_text() { combo Control_L a; sleep 0.2; combo Control_L c; sleep 0.3; clipboard; }

# app_start <cmd...>: start a test app. app_stop ends its processes, found
# by the E2E_APP marker in their environment, and the owners of the windows
# it opened: VS Code's main process drops the environment.
window_pids() { val "global.get_window_actors().map(a => a.meta_window.get_pid()).filter(p => p > 0).join(' ')" | tr ' ' '\n' | sort -u; }
app_start() {
  APP_ID=app$RANDOM$RANDOM; APP_WINDOWS_BEFORE=$(window_pids)
  E2E_APP=$APP_ID setsid "$@" > "$E2E_WORK/app.log" 2>&1 &
}
app_pids() {
  grep -lsz "^E2E_APP=$APP_ID\$" /proc/[0-9]*/environ | cut -d/ -f3
  comm -13 <(echo "$APP_WINDOWS_BEFORE") <(window_pids)
}
app_stop() {
  kill -TERM $(app_pids) 2>/dev/null
  for i in $(seq 20); do [ -z "$(app_pids)" ] && break; sleep 0.2; done
  kill -9 $(app_pids) 2>/dev/null; sleep 0.3
}

# click_focused: click the middle of the focused window, for apps that only
# focus their text area on a click (Electron).
click_focused() {
  ev "const C=imports.gi.Clutter, G=imports.gi.GLib; if(!global._vp) global._vp=C.get_default_backend().get_default_seat().create_virtual_device(C.InputDeviceType.POINTER_DEVICE); const r=global.display.focus_window.get_frame_rect(), t=G.get_monotonic_time(); global._vp.notify_absolute_motion(t, r.x+r.width/2, r.y+r.height/2); global._vp.notify_button(t+1, C.BUTTON_PRIMARY, C.ButtonState.PRESSED); global._vp.notify_button(t+2, C.BUTTON_PRIMARY, C.ButtonState.RELEASED); 'ok'" >/dev/null
}
