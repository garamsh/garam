# garam-cli — the one client CLI, the `garam` a person signs in with,
# carrying every service's client commands (ADR-0120, ADR-0133). Its
# verbs are every module's (#1661); `make -C garam-cli ci` is its gate.
# Its suites run in the platform's, which builds this
# binary.

include ../tooling/make/go.mk

# The coverage test reads api/openapi.yaml, outside the module (go.mk).
GO_TEST_COUNT := -count=1

.PHONY: ci format lint vet-cross test build gen check-gen

ci: format lint test build check-gen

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

# gen regenerates the commands cligen derives from the platform's
# browser API (ADR-0122).
gen:
	go run ./internal/cli/cligen

# The output cligen owns, read from its source, since cligen does not
# delete what it stops producing. The path is literal rather than a
# glob: a glob expands against the working tree, so a deleted generated
# file would fall outside it and read as clean (#360).
GEN_PATHS := $(shell sed -n 's|^\t[a-z]*OutPath *= "\(.*\)"$$|\1|p' internal/cli/cligen/main.go)

check-gen:
	$(go-check-gen)
