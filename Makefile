BINARY  := prodia
PKG     := github.com/prodialabs/prodia-cli
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X $(PKG)/cmd.Version=$(VERSION)
GO      ?= go

.PHONY: build install run test vet fmt tidy clean release tag

build:
	$(GO) build -ldflags '$(LDFLAGS)' -o bin/$(BINARY) .

install:
	@dest=$$($(GO) env GOBIN); \
	if [ -z "$$dest" ]; then dest=$$($(GO) env GOPATH)/bin; fi; \
	mkdir -p $$dest; \
	$(GO) build -ldflags '$(LDFLAGS)' -o $$dest/$(BINARY) . && \
	echo "installed: $$dest/$(BINARY)"

run:
	$(GO) run . $(ARGS)

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin

# Cross-compiled release binaries into ./dist, plus a sha256 checksums file
# that the install.sh script verifies against.
release: clean
	@mkdir -p dist
	@for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64; do \
		os=$${target%/*}; arch=$${target#*/}; \
		ext=""; if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		echo "building $$os/$$arch"; \
		GOOS=$$os GOARCH=$$arch $(GO) build -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-$$os-$$arch$$ext .; \
	done
	@echo "writing dist/checksums.txt"
	@cd dist && \
		if command -v sha256sum >/dev/null 2>&1; then \
			sha256sum $(BINARY)-* > checksums.txt; \
		else \
			shasum -a 256 $(BINARY)-* > checksums.txt; \
		fi
	@cat dist/checksums.txt

# Tag the current commit and push — fires the release workflow.
# Usage: make tag V=0.1.0
tag:
	@if [ -z "$(V)" ]; then echo "usage: make tag V=0.1.0"; exit 1; fi
	@if ! echo "$(V)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.]+)?$$'; then \
		echo "version must look like 1.2.3 or 1.2.3-rc.1 (got: $(V))"; exit 1; \
	fi
	@if [ -n "$$(git status --porcelain)" ]; then echo "working tree is dirty — commit first"; exit 1; fi
	git tag -a v$(V) -m "release v$(V)"
	git push origin v$(V)
	@echo "pushed v$(V) — watch https://github.com/prodialabs/prodia-cli/actions"
