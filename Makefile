PREFIX_BIN  ?= $(HOME)/.local/bin
SYSTEMD_DIR ?= $(HOME)/.config/systemd/user
DBUS_DIR    ?= $(HOME)/.local/share/dbus-1/services

.PHONY: build test vet install uninstall clean

build:
	go build -o bin/dictation ./cmd/dictation
	go build -o bin/dictationd ./cmd/dictationd

test:
	go test -race ./...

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

uninstall:
	-systemctl --user disable --now dictationd.service
	rm -f $(PREFIX_BIN)/dictation $(PREFIX_BIN)/dictationd
	rm -f $(SYSTEMD_DIR)/dictationd.service $(DBUS_DIR)/io.github.chirag3003.Dictation.service
	systemctl --user daemon-reload

clean:
	rm -rf bin
