#!/bin/sh
# Builds dist/dictation_<version>_<arch>.deb from the repo root.
#
# Layout:
#   /usr/bin/dictation, /usr/bin/dictationd
#   /usr/lib/dictation/          sherpa-onnx + onnxruntime shared libraries
#                                (binaries carry an rpath to it)
#   /usr/lib/systemd/user/dictationd.service   (enabled --global in postinst)
#   /usr/share/dbus-1/services/  D-Bus activation file
#   /usr/share/applications/     desktop launcher
#   /usr/share/gnome-shell/extensions/<uuid>/  extension, system-wide
#   /usr/share/dictation/udev/   optional Right Ctrl udev rule (not active;
#                                copy to /etc/udev/rules.d to opt in)
#
# Hub (Wails v3, GTK3): built as /usr/bin/dictation-hub with its desktop
# launcher; set HUB_BIN to use a prebuilt binary instead, or NO_HUB=1 to
# leave it out.
#
# User data (~/.config/dictation, ~/.local/share/dictation, models) is
# never touched by install or removal.
set -eu
cd "$(dirname "$0")/../.."

VERSION=${VERSION:-0.0.0~$(git rev-parse --short HEAD 2>/dev/null || echo dev)}
ARCH=${ARCH:-$(dpkg --print-architecture)}
UUID=dictation@chirag3003.github.io
LIBDIR=/usr/lib/dictation
OUT=dist
ROOT=$OUT/root

rm -rf "$ROOT"
mkdir -p "$ROOT/DEBIAN"

CGO_LDFLAGS="-Wl,-rpath,$LIBDIR ${CGO_LDFLAGS:-}" go build -trimpath -o "$ROOT/usr/bin/dictation" ./cmd/dictation
CGO_LDFLAGS="-Wl,-rpath,$LIBDIR ${CGO_LDFLAGS:-}" go build -trimpath -o "$ROOT/usr/bin/dictationd" ./cmd/dictationd
if [ -n "${HUB_BIN:-}" ]; then
	install -Dm755 "$HUB_BIN" "$ROOT/usr/bin/dictation-hub"
elif [ -z "${NO_HUB:-}" ]; then
	go build -trimpath -tags gtk3 -o "$ROOT/usr/bin/dictation-hub" ./cmd/dictation-hub
fi
if [ -e "$ROOT/usr/bin/dictation-hub" ]; then
	# The shared launcher opens the Tauri Hub (make install); the .deb still
	# ships the Wails Hub, so point the launcher back at it.
	sed -e 's/^Exec=.*/Exec=dictation-hub/' -e 's/^StartupWMClass=.*/StartupWMClass=dictation-hub/' \
		packaging/applications/io.github.chirag3003.Dictation.Hub.desktop \
		| install -Dm644 /dev/stdin "$ROOT/usr/share/applications/io.github.chirag3003.Dictation.Hub.desktop"
fi

case "$ARCH" in
amd64) TRIPLE=x86_64-unknown-linux-gnu ;;
arm64) TRIPLE=aarch64-unknown-linux-gnu ;;
armhf) TRIPLE=arm-unknown-linux-gnueabihf ;;
*) echo "unsupported arch $ARCH" >&2; exit 1 ;;
esac
SHERPA=$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-linux/v2)
install -d "$ROOT$LIBDIR"
install -m644 "$SHERPA/lib/$TRIPLE"/*.so "$ROOT$LIBDIR/"

sed 's|^ExecStart=.*|ExecStart=/usr/bin/dictationd|' packaging/systemd/dictationd.service \
	| install -Dm644 /dev/stdin "$ROOT/usr/lib/systemd/user/dictationd.service"
install -Dm644 packaging/dbus/io.github.chirag3003.Dictation.service "$ROOT/usr/share/dbus-1/services/io.github.chirag3003.Dictation.service"
install -Dm644 packaging/applications/io.github.chirag3003.Dictation.desktop "$ROOT/usr/share/applications/io.github.chirag3003.Dictation.desktop"
install -Dm644 packaging/udev/70-dictation-right-ctrl.rules "$ROOT/usr/share/dictation/udev/70-dictation-right-ctrl.rules"

EXT=$ROOT/usr/share/gnome-shell/extensions/$UUID
EXT_SRC=../../apps/$UUID
install -d "$EXT/schemas"
install -m644 $EXT_SRC/metadata.json $EXT_SRC/*.js $EXT_SRC/stylesheet.css "$EXT/"
install -m644 $EXT_SRC/schemas/*.gschema.xml "$EXT/schemas/"
glib-compile-schemas "$EXT/schemas"

sed -e "s/@VERSION@/$VERSION/" -e "s/@ARCH@/$ARCH/" packaging/deb/control.in > "$ROOT/DEBIAN/control"
echo "Installed-Size: $(du -sk --exclude=DEBIAN "$ROOT" | cut -f1)" >> "$ROOT/DEBIAN/control"
install -m755 packaging/deb/postinst packaging/deb/prerm "$ROOT/DEBIAN/"

dpkg-deb --root-owner-group --build "$ROOT" "$OUT/dictation_${VERSION}_${ARCH}.deb"
rm -rf "$ROOT"
