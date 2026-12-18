# lib/tracing — the trace setup of a garam process, from the standard
# OpenTelemetry environment (#2961). Its verbs are every module's (#1661);
# `make -C lib/tracing ci` is its gate.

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
