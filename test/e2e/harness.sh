#!/bin/bash
# Runs a headless GNOME Shell with an isolated HOME and the Dictation
# extension enabled, then runs "$@" against it. Run under dbus-run-session.
set -u
T=$(cd "$(dirname "$0")" && pwd)
R=$(cd "$T/../.." && pwd)
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
export E2E_WORK=$WORK E2E_REPO=$R E2E_REAL_DATA_HOME=${XDG_DATA_HOME:-$HOME/.local/share}
export HOME=$WORK/home XDG_CONFIG_HOME=$WORK/home/.config XDG_DATA_HOME=$WORK/home/.local/share XDG_CACHE_HOME=$WORK/home/.cache
export XDG_RUNTIME_DIR=$WORK/run GSETTINGS_BACKEND=dconf
mkdir -p "$XDG_DATA_HOME/gnome-shell/extensions" "$XDG_RUNTIME_DIR"; chmod 700 "$XDG_RUNTIME_DIR"
cp -r "$T"/extensions/* "$R"/extension/* "$XDG_DATA_HOME/gnome-shell/extensions/"
glib-compile-schemas "$XDG_DATA_HOME/gnome-shell/extensions/dictation@chirag3003.github.io/schemas"
unset DISPLAY WAYLAND_DISPLAY GTK_IM_MODULE
gsettings set org.gnome.shell welcome-dialog-last-shown-version '999'
gnome-shell --headless --wayland --no-x11 --virtual-monitor 1280x800 --wayland-display wl-dictation-e2e > "$WORK/shell.log" 2>&1 &
SHELL_PID=$!
for i in $(seq 100); do gdbus introspect --session --dest org.gnome.Shell --object-path /org/gnome/Shell >/dev/null 2>&1 && break; sleep 0.2; done
gnome-extensions enable unsafe-mode@dictation.test
gnome-extensions enable dictation@chirag3003.github.io
for i in $(seq 50); do
  gdbus call --session --dest org.gnome.Shell --object-path /org/gnome/Shell --method org.gnome.Shell.Eval 'global.context.unsafe_mode' 2>/dev/null | grep -q "true, 'true'" && break
  sleep 0.2
done
export WAYLAND_DISPLAY=wl-dictation-e2e GDK_BACKEND=wayland
"$@"; rc=$?
kill $SHELL_PID; wait $SHELL_PID 2>/dev/null
exit $rc
