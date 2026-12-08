PREFIX_BIN  ?= $(HOME)/.local/bin
SYSTEMD_DIR ?= $(HOME)/.config/systemd/user
DBUS_DIR    ?= $(HOME)/.local/share/dbus-1/services
APPS_DIR    ?= $(HOME)/.local/share/applications
EXT_UUID    := dictation@chirag3003.github.io
EXT_DIR     ?= $(HOME)/.local/share/gnome-shell/extensions/$(EXT_UUID)

# The Hub (Wails v3) builds against GTK3 and WebKitGTK 4.1
# (libgtk-3-dev, libwebkit2gtk-4.1-dev).
HUB_TAGS := gtk3

.PHONY: build hub test e2e eval vet install install-extension uninstall clean deb

build:
	go build -o bin/dictation ./cmd/dictation
	go build -o bin/dictationd ./cmd/dictationd

hub:
	go build -tags $(HUB_TAGS) -o bin/dictation-hub ./cmd/dictation-hub

test:
	go test -race ./...

# End to end in a headless GNOME Shell (needs the model): Hold-to-talk,
# Hands-free with cancel and the Overlay, and Insertion across apps.
# Each runs in its own scope with a hard memory cap, so a runaway test is
# killed instead of the desktop.
E2E_TESTS ?= hold-to-talk hands-free insertion
E2E_MEMORY_MAX ?= 4G
e2e: build
	@fails=0; for t in $(E2E_TESTS); do echo "== $$t"; \
	  systemd-run --user --scope --quiet -p MemoryMax=$(E2E_MEMORY_MAX) -p MemorySwapMax=0 \
	    dbus-run-session -- test/e2e/harness.sh test/e2e/$$t.sh || fails=1; done; exit $$fails

# Cleanup evaluation (issue #23): scores each installed Cleanup model on the
# bundled test set and prints a per-model report. Loads real models, so it
# never runs as part of `make test`. Example:
#   make eval LLAMA_DIR=/path/to/llama-server-builds EVAL_ARGS="-pull"
LLAMA_DIR ?=
EVAL_ARGS ?=
eval:
	go run -tags eval ./cmd/cleanup-eval -llama-dir "$(LLAMA_DIR)" $(EVAL_ARGS)

vet:
	go vet ./...

# Local install for the current user. The binaries find the sherpa-onnx
# shared libraries in the Go module cache through their rpath.
install: build hub
	install -Dm755 bin/dictation $(PREFIX_BIN)/dictation
	install -Dm755 bin/dictationd $(PREFIX_BIN)/dictationd
	install -Dm755 bin/dictation-hub $(PREFIX_BIN)/dictation-hub
	install -Dm644 packaging/systemd/dictationd.service $(SYSTEMD_DIR)/dictationd.service
	install -Dm644 packaging/dbus/io.github.chirag3003.Dictation.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service
	install -Dm644 packaging/applications/io.github.chirag3003.Dictation.desktop $(APPS_DIR)/io.github.chirag3003.Dictation.desktop
	install -Dm644 packaging/applications/io.github.chirag3003.Dictation.Hub.desktop $(APPS_DIR)/io.github.chirag3003.Dictation.Hub.desktop
	systemctl --user daemon-reload
	systemctl --user enable dictationd.service
	systemctl --user restart dictationd.service

# The extension loads at the next login (Wayland cannot restart the Shell).
install-extension:
	rm -rf $(EXT_DIR)
	install -d $(EXT_DIR)/schemas
	install -m644 extension/$(EXT_UUID)/metadata.json extension/$(EXT_UUID)/*.js extension/$(EXT_UUID)/stylesheet.css $(EXT_DIR)/
	install -m644 extension/$(EXT_UUID)/schemas/*.gschema.xml $(EXT_DIR)/schemas/
	glib-compile-schemas $(EXT_DIR)/schemas
	gnome-extensions enable $(EXT_UUID) || echo "log out and back in, then: gnome-extensions enable $(EXT_UUID)"

uninstall:
	-systemctl --user disable --now dictationd.service
	rm -f $(PREFIX_BIN)/dictation $(PREFIX_BIN)/dictationd $(PREFIX_BIN)/dictation-hub
	-gnome-extensions disable $(EXT_UUID)
	rm -rf $(EXT_DIR)
	rm -f $(SYSTEMD_DIR)/dictationd.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service $(APPS_DIR)/io.github.chirag3003.Dictation.desktop $(APPS_DIR)/io.github.chirag3003.Dictation.Hub.desktop
	systemctl --user daemon-reload

# Debian package in dist/ (see packaging/deb/build.sh).
deb:
	packaging/deb/build.sh

clean:
	rm -rf bin dist
