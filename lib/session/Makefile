# lib/session — the person's session with the platform, signed in by
# the device grant and kept in a credentials file (ADR-0120,
# ADR-0202). Its verbs are every module's (#1661);
# `make -C lib/session ci` is its gate.

include ../../tooling/make/go.mk

.PHONY: ci format lint vet-cross test build

ci: format lint test build

format:
	$(go-format)

lint: vet-cross
	$(go-vet)
	$(go-tidy-check)

# Vetted for the other OSes it ships for, so a Unix-only call fails
# here and not on a user's machine (#2659).
vet-cross:
	$(call go-vet-cross,windows)
	$(call go-vet-cross,darwin)

test:
	$(go-test)

build:
	$(go-build)
