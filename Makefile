.DEFAULT_GOAL := help
APP := pve
VERSION ?= v$(shell date +%Y%m%d)-$(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin
LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)"
GOENV := CGO_ENABLED=0
SHA256SUM := $(shell command -v sha256sum >/dev/null 2>&1 && echo sha256sum || echo "shasum -a 256")
GO ?= go
GO_PACKAGES ?= ./...

SUFFIX := $(if $(filter windows,$(GOOS)),.exe)
BINARY := $(APP)-$(VERSION)-$(GOOS)-$(GOARCH)$(SUFFIX)
ARCHIVE := $(APP)_$(VERSION)_$(GOOS)_$(GOARCH).$(if $(SUFFIX),zip,tar.gz)

.PHONY: setup ci-install ci version build-os package-os coverage go-coverage
.PHONY: all build dist install uninstall fmt check test test-race docs docs-check completions completions-check validate clean help go-check go-test go-build

all: fmt check test build docs-check

setup: ci-install

ci-install:
	$(GO) mod download

ci:
	$(MAKE) ci-install
	$(MAKE) check
	$(MAKE) test
	$(MAKE) build

version:
	@echo "$(VERSION)"

build:
	$(GOENV) $(GO) build $(LDFLAGS) -o bin/$(APP) ./main.go

go-build: build

# The checksum names the file as downloaded from GitHub Release.
build-os:
	@case "$(GOOS)" in linux|darwin|windows) ;; *) echo "Set GOOS to linux, darwin or windows" >&2; exit 2 ;; esac
	@case "$(GOARCH)" in amd64|arm64) ;; *) echo "Set GOARCH to amd64 or arm64" >&2; exit 2 ;; esac
	@mkdir -p dist
	$(GOENV) GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build -trimpath $(LDFLAGS) -o "dist/$(BINARY)" ./main.go
	cd dist && $(SHA256SUM) "$(BINARY)" > "$(BINARY).sha256"

# Build the WebDAV archive from the same binary, with no stale archive entries.
package-os: build-os
	@set -eu; stage=$$(mktemp -d dist/package.XXXXXXXX); \
	trap 'rm -rf "$$stage"' EXIT; \
	cp "dist/$(BINARY)" "$$stage/$(APP)$(SUFFIX)"; \
	cp LICENSE "$$stage/"; \
	if [ "$(GOOS)" = windows ]; then \
		(cd "$$stage" && zip -q "$(ARCHIVE)" "$(APP)$(SUFFIX)" LICENSE); \
	else \
		(cd "$$stage" && tar -czf "$(ARCHIVE)" "$(APP)" LICENSE); \
	fi; \
	mv "$$stage/$(ARCHIVE)" dist/
	cd dist && $(SHA256SUM) "$(ARCHIVE)" > "$(ARCHIVE).sha256"

dist:
	@set -eu; for goos in linux darwin windows; do \
		for goarch in amd64 arm64; do \
			$(MAKE) build-os GOOS=$$goos GOARCH=$$goarch VERSION="$(VERSION)" COMMIT="$(COMMIT)" DATE="$(DATE)"; \
		done; \
	done

install: build
	install -d "$(DESTDIR)$(BINDIR)"
	install -m 0755 "bin/$(APP)" "$(DESTDIR)$(BINDIR)/$(APP)"

uninstall:
	rm -f "$(DESTDIR)$(BINDIR)/$(APP)"

fmt:
	$(GO) fmt $(GO_PACKAGES)

go-check:
	@files=$$(gofmt -l cmd internal scripts/docgen main.go) && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	$(GO) mod tidy -diff
	$(GO) mod verify
	$(GO) vet $(GO_PACKAGES)

check: go-check

go-test:
	$(GO) test $(GO_PACKAGES)

test: go-test

coverage: go-coverage

go-coverage:
	$(GO) test -covermode=atomic -coverprofile=coverage.out $(GO_PACKAGES)
	@test -s coverage.out

test-race:
	$(GO) test -race $(GO_PACKAGES)

clean:
	rm -rf bin dist coverage.out

help:
	@echo "make help   - list these targets"
	@echo "make setup  - download Go dependencies (alias of ci-install)"
	@echo "make ci-install - download Go dependencies"
	@echo "make ci     - run ci-install, check, test and build in sequence"
	@echo "make version - print the build version"
	@echo "make build-os GOOS=linux GOARCH=amd64 - build one binary and checksum"
	@echo "make package-os GOOS=linux GOARCH=amd64 - build and archive one binary with LICENSE"
	@echo "make coverage - run Go tests and write coverage.out (alias of go-coverage)"
	@echo "make completions-check - verify generated Bash, Zsh and Fish scripts"
	@echo "make build  - build binary"
	@echo "make dist   - build release binaries"
	@echo "make install - install binary"
	@echo "make uninstall - remove installed binary"
	@echo "make fmt    - format code"
	@echo "make check  - check formatting, modules and go vet (alias of go-check)"
	@echo "make test   - run tests"
	@echo "make test-race - run tests with the race detector"
	@echo "make docs   - regenerate command and schema references"
	@echo "make docs-check - verify generated references"
	@echo "make completions - generate shell scripts"
	@echo "make validate - run the release gate"
	@echo "make clean  - clean generated artifacts"
	@echo "make go-check - check formatting, modules and go vet (alias of check)"
	@echo "make go-test - run tests (alias of test)"
	@echo "make go-build - build binary (alias of build)"

docs:
	$(GO) run ./scripts/docgen

docs-check:
	$(GO) run ./scripts/docgen -check

completions: build
	@mkdir -p dist/completions
	@for shell in bash zsh fish; do bin/pve completion $$shell > dist/completions/pve.$$shell; done

validate:
	$(MAKE) fmt check test test-race build docs-check

completions-check: completions
	bash -n dist/completions/pve.bash
	zsh -n dist/completions/pve.zsh
	fish --no-execute dist/completions/pve.fish
