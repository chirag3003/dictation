PREFIX_BIN  ?= $(HOME)/.local/bin
SYSTEMD_DIR ?= $(HOME)/.config/systemd/user
DBUS_DIR    ?= $(HOME)/.local/share/dbus-1/services
APPS_DIR    ?= $(HOME)/.local/share/applications
EXT_UUID    := dictation@chirag3003.github.io
EXT_DIR     ?= $(HOME)/.local/share/gnome-shell/extensions/$(EXT_UUID)
# The extension's source lives in its own workspace project.
EXT_SRC     := ../../apps/$(EXT_UUID)

# The legacy Hub (Wails v3) builds against GTK3 and WebKitGTK 4.1
# (libgtk-3-dev, libwebkit2gtk-4.1-dev). It is no longer installed.
HUB_TAGS := gtk3

# The Hub (Tauri, ADR 0008): apps/desktop, built through moon, which
# provides node, pnpm and rust. It needs the same GTK3 and WebKitGTK 4.1
# development packages, plus librsvg2-dev, libssl-dev and libxdo-dev.
MOON        ?= moon
DESKTOP_DIR := ../../apps/desktop
DESKTOP_BIN := $(DESKTOP_DIR)/src-tauri/target/release/dictation-desktop

.PHONY: build bridge hub desktop test e2e eval vet install install-extension uninstall clean deb llama

build:
	go build -o bin/dictation ./cmd/dictation
	go build -o bin/dictationd ./cmd/dictationd

bridge:
	go build -o bin/dictation-hub-bridge ./cmd/dictation-hub-bridge

hub:
	go build -tags $(HUB_TAGS) -o bin/dictation-hub ./cmd/dictation-hub

# The Tauri Hub's release binary. desktop:sidecar builds the Go bridge and
# stages it for tauri-build; the bridge is installed next to the Hub, where
# Tauri looks for its sidecar.
desktop:
	cd ../.. && $(MOON) run desktop:sidecar
	cd ../.. && $(MOON) run desktop:tauri -- build --no-bundle

test:
	go test -race ./...

# End to end in a headless GNOME Shell (needs the model): Hold-to-talk,
# Hands-free with cancel and the Overlay, and Insertion across apps.
# Each runs in its own scope with a hard memory cap, so a runaway test is
# killed instead of the desktop.
E2E_TESTS ?= bridge hold-to-talk hands-free insertion
E2E_MEMORY_MAX ?= 4G
e2e: build bridge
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
install: build desktop
	install -Dm755 bin/dictation $(PREFIX_BIN)/dictation
	install -Dm755 bin/dictationd $(PREFIX_BIN)/dictationd
	install -Dm755 $(DESKTOP_BIN) $(PREFIX_BIN)/dictation-desktop
	install -Dm755 bin/dictation-hub-bridge $(PREFIX_BIN)/dictation-hub-bridge
	rm -f $(PREFIX_BIN)/dictation-hub
	@[ -e $(PREFIX_BIN)/llama-server-vulkan ] || echo "note: no llama-server for the Cleanup LLM; run: make llama"
	install -Dm644 packaging/systemd/dictationd.service $(SYSTEMD_DIR)/dictationd.service
	install -Dm644 packaging/dbus/io.github.chirag3003.Dictation.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service
	install -Dm644 packaging/applications/io.github.chirag3003.Dictation.desktop $(APPS_DIR)/io.github.chirag3003.Dictation.desktop
	install -Dm644 packaging/applications/io.github.chirag3003.Dictation.Hub.desktop $(APPS_DIR)/io.github.chirag3003.Dictation.Hub.desktop
	systemctl --user daemon-reload
	systemctl --user enable dictationd.service
	systemctl --user restart dictationd.service

# llama-server for the Cleanup LLM: the latest ggml-org/llama.cpp Ubuntu
# Vulkan x64 release, unpacked into LLAMA_LIB and linked as
# $(PREFIX_BIN)/llama-server-vulkan, where dictationd looks for it.
LLAMA_LIB ?= $(HOME)/.local/lib/dictation/llama
LLAMA_API := https://api.github.com/repos/ggml-org/llama.cpp/releases/latest
llama:
	@set -e; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	url=$$(curl -fsSL $(LLAMA_API) | grep -o '"browser_download_url": *"[^"]*ubuntu-vulkan-x64[^"]*\.\(zip\|tar\.gz\)"' | head -n1 | sed 's/.*"\(https[^"]*\)"/\1/'); \
	[ -n "$$url" ] || { echo "no ubuntu-vulkan-x64 asset in the latest llama.cpp release"; exit 1; }; \
	echo "downloading $$url"; \
	curl -fL -o "$$tmp/$${url##*/}" "$$url"; \
	mkdir "$$tmp/x"; \
	case "$$url" in *.zip) unzip -q "$$tmp/$${url##*/}" -d "$$tmp/x" ;; *) tar -xzf "$$tmp/$${url##*/}" -C "$$tmp/x" ;; esac; \
	bin=$$(find "$$tmp/x" -type f -name llama-server | head -n1); \
	[ -n "$$bin" ] || { echo "llama-server not found in the archive"; exit 1; }; \
	install -d "$(LLAMA_LIB)" "$(PREFIX_BIN)"; \
	cp -a "$$(dirname "$$bin")"/. "$(LLAMA_LIB)"/; \
	ln -sfn "$(LLAMA_LIB)/llama-server" "$(PREFIX_BIN)/llama-server-vulkan"; \
	echo "installed $(LLAMA_LIB)/llama-server as $(PREFIX_BIN)/llama-server-vulkan"

# The extension loads at the next login (Wayland cannot restart the Shell).
install-extension:
	rm -rf $(EXT_DIR)
	install -d $(EXT_DIR)/schemas
	install -m644 $(EXT_SRC)/metadata.json $(EXT_SRC)/*.js $(EXT_SRC)/stylesheet.css $(EXT_DIR)/
	install -m644 $(EXT_SRC)/schemas/*.gschema.xml $(EXT_DIR)/schemas/
	glib-compile-schemas $(EXT_DIR)/schemas
	gnome-extensions enable $(EXT_UUID) || echo "log out and back in, then: gnome-extensions enable $(EXT_UUID)"

uninstall:
	-systemctl --user disable --now dictationd.service
	rm -f $(PREFIX_BIN)/dictation $(PREFIX_BIN)/dictationd $(PREFIX_BIN)/dictation-desktop $(PREFIX_BIN)/dictation-hub-bridge $(PREFIX_BIN)/dictation-hub
	-gnome-extensions disable $(EXT_UUID)
	rm -rf $(EXT_DIR)
	rm -f $(SYSTEMD_DIR)/dictationd.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service $(APPS_DIR)/io.github.chirag3003.Dictation.desktop $(APPS_DIR)/io.github.chirag3003.Dictation.Hub.desktop
	systemctl --user daemon-reload

# Debian package in dist/ (see packaging/deb/build.sh).
deb:
	packaging/deb/build.sh

clean:
	rm -rf bin dist
