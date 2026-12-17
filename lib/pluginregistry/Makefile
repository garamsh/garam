# lib/pluginregistry — a workspace plugin's versions read from its OCI
# registry, and garam's default plugin list (garam#3002, garam-bot ADR 0098).
# `make -C lib/pluginregistry ci` is its gate.

include ../../tooling/make/go.mk

.PHONY: ci format lint test build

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
