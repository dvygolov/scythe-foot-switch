# Cross-compiles the Windows binary from any OS (no cgo, no toolchain).
BIN ?= sfs.exe
GOOS = windows
GOARCH ?= amd64

.PHONY: all build arm64 manifest proxy clean test vet

all: build

build: manifest
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $(BIN) ./cmd/sfs

# The Windows manifest supplies visual styles and per-monitor DPI awareness.
manifest:
	cd cmd/sfs && GOOS=windows GOARCH=$(GOARCH) go run github.com/akavel/rsrc@v0.10.2 \
		-arch $(GOARCH) -manifest app.manifest -o rsrc_windows_$(GOARCH).syso

arm64:
	$(MAKE) build GOARCH=arm64 BIN=$(BIN)

# macOS build (needs cgo and the Xcode command line tools).
macos:
	CGO_ENABLED=1 GOOS=darwin GOARCH=$(shell go env GOARCH) go build -trimpath -ldflags "-s -w" -o sfs-macos ./cmd/sfs

# Linux build (pure Go, hidraw backend).
linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o sfs-linux ./cmd/sfs

vet:
	GOOS=$(GOOS) go vet -unsafeptr=false ./...

test:
	go test ./...

# Debugging proxies for the original 2009 vendor tool (32-bit, needs mingw).
proxy:
	./tools/proxy/build.sh

clean:
	rm -f $(BIN)
	rm -rf tools/proxy/dist
