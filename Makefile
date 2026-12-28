.DEFAULT_GOAL := help
.PHONY: help build install uninstall clean test vet check cross dist

GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS ?= -s -w -X main.version=$(VERSION)
BINDIR ?= $(if $(PREFIX),$(PREFIX),$(HOME)/.local)/bin
PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 linux/arm windows/amd64

help:
	@printf '%s\n' 'Build:' '  build       build bin/doccheck' \
	  '  install     install in $(DESTDIR)$(BINDIR)' '  uninstall   remove installed binary' \
	  'Checks:' '  test        run race tests' '  vet         run go vet' \
	  '  check       format check, vet, test, cross and self-check' \
	  'Packaging:' '  cross       build all release platforms in bin/' \
	  '  dist        package binaries and checksums in dist/' '  clean       remove bin/ and dist/'

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/doccheck .

install: build
	install -d "$(DESTDIR)$(BINDIR)"
	install -m 0755 bin/doccheck "$(DESTDIR)$(BINDIR)/doccheck"

uninstall:
	rm -f "$(DESTDIR)$(BINDIR)/doccheck"

test:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

check: vet test build cross
	@files=$$(gofmt -l *.go) && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	sh -n install.sh
	sh install_test.sh
	bin/doccheck -review .

cross:
	@set -e; for p in $(PLATFORMS); do \
	  os=$${p%/*}; arch=$${p#*/}; ext=; if [ "$$os" = windows ]; then ext=.exe; fi; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' \
	    -o "bin/doccheck-$$os-$$arch$$ext" .; \
	done

dist: cross
	rm -rf dist
	mkdir dist
	cp bin/doccheck-* LICENSE NOTICE dist/
	cd dist && LC_ALL=C shasum -a 256 doccheck-* > checksums.txt

clean:
	rm -rf bin dist
