BINARY      := sshm
INSTALL_DIR := $(HOME)/.local/bin
VERSION     ?= $(shell git describe --tags --exact-match 2>/dev/null || date +"%Y.%m.%d-dev")
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE        ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS     := -s -w -X sshm/cmd.Version=$(VERSION) -X sshm/cmd.Commit=$(COMMIT) -X sshm/cmd.Date=$(DATE)

.PHONY: build install test vet fmt clean

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) .

install: build
	mkdir -p $(INSTALL_DIR)
	install -m 755 bin/$(BINARY) $(INSTALL_DIR)/$(BINARY)

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -rf bin dist
