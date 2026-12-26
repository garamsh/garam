# garam-launch — the program the package installs as
# /usr/bin/garam-desktop and /usr/bin/garam-bot, which picks the version
# to run and becomes it, and garam-install, which root runs to install a
# newer package (ADR-0395). Its verbs are every module's (#1661);
# `make -C garam-launch ci` is its gate.

include ../tooling/make/go.mk

.PHONY: ci format lint test build package-build

ci: format lint test build

format:
	$(go-format)

lint:
	$(go-vet)
	$(go-tidy-check)

test:
	$(go-test)

build:
	$(go-build)

# The two programs the root's `package-files` takes, which link no
# library.
OUT ?= ../packaging/out

package-build:
	CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags='-s -w' -o $(OUT)/ ./cmd/garam-launch ./cmd/garam-install
