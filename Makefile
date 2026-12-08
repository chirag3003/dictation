PREFIX_BIN  ?= $(HOME)/.local/bin
SYSTEMD_DIR ?= $(HOME)/.config/systemd/user
DBUS_DIR    ?= $(HOME)/.local/share/dbus-1/services
EXT_UUID    := dictation@chirag3003.github.io
EXT_DIR     ?= $(HOME)/.local/share/gnome-shell/extensions/$(EXT_UUID)

.PHONY: build test e2e vet install install-extension uninstall clean

build:
	go build -o bin/dictation ./cmd/dictation
	go build -o bin/dictationd ./cmd/dictationd

test:
	go test -race ./...

# Hold-to-talk end to end in a headless GNOME Shell (needs the model).
e2e: build
	dbus-run-session -- test/e2e/harness.sh test/e2e/hold-to-talk.sh

vet:
	go vet ./...

# Local install for the current user. The binaries find the sherpa-onnx
# shared libraries in the Go module cache through their rpath.
install: build
	install -Dm755 bin/dictation $(PREFIX_BIN)/dictation
	install -Dm755 bin/dictationd $(PREFIX_BIN)/dictationd
	install -Dm644 packaging/systemd/dictationd.service $(SYSTEMD_DIR)/dictationd.service
	install -Dm644 packaging/dbus/io.github.chirag3003.Dictation.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service
	systemctl --user daemon-reload
	systemctl --user enable dictationd.service
	systemctl --user restart dictationd.service

# The extension loads at the next login (Wayland cannot restart the Shell).
install-extension:
	rm -rf $(EXT_DIR)
	install -d $(EXT_DIR)/schemas
	install -m644 extension/$(EXT_UUID)/metadata.json extension/$(EXT_UUID)/extension.js $(EXT_DIR)/
	install -m644 extension/$(EXT_UUID)/schemas/*.gschema.xml $(EXT_DIR)/schemas/
	glib-compile-schemas $(EXT_DIR)/schemas
	gnome-extensions enable $(EXT_UUID) || echo "log out and back in, then: gnome-extensions enable $(EXT_UUID)"

uninstall:
	-systemctl --user disable --now dictationd.service
	rm -f $(PREFIX_BIN)/dictation $(PREFIX_BIN)/dictationd
	-gnome-extensions disable $(EXT_UUID)
	rm -rf $(EXT_DIR)
	rm -f $(SYSTEMD_DIR)/dictationd.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service
	systemctl --user daemon-reload

clean:
	rm -rf bin
