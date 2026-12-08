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
