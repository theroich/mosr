BINARY := mosr
PKG := ./cmd/mosr
MODULE := github.com/theroich/mosr

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(MODULE)/internal/cli.Version=$(VERSION) \
	-X $(MODULE)/internal/cli.Commit=$(COMMIT) \
	-X $(MODULE)/internal/cli.BuildDate=$(BUILD_DATE)

.PHONY: build install test clean release

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

install:
	go install -ldflags "$(LDFLAGS)" $(PKG)

test:
	go vet ./...
	go test -race -count=1 ./...

clean:
	rm -f $(BINARY)
	rm -rf dist

release:
ifneq ($(origin VERSION),command line)
	@echo "Usage: make release VERSION=v0.1.0"
	@exit 1
endif
	@printf '%s' "$(VERSION)" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$$' || { \
		echo "Error: VERSION must match SemVer (e.g. v0.1.0 or v0.1.0-rc.1), got '$(VERSION)'"; \
		exit 1; \
	}
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Error: working tree is not clean. Commit or stash changes before tagging a release."; \
		exit 1; \
	fi
	git tag -a "$(VERSION)" -m "Release $(VERSION)"
	git push origin "$(VERSION)"
