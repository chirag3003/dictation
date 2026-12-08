.PHONY: build test vet clean

build:
	go build -o bin/dictation ./cmd/dictation

test:
	go test -race ./...

vet:
	go vet ./...

clean:
	rm -rf bin
