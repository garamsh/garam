# The version of golangci-lint every lint path builds and runs: the root and api
# modules through the root Makefile, and the operator through operator/Makefile,
# which includes this file. Each builds the binary itself with `go install` under
# its own module's Go toolchain, so no one depends on the binary on their PATH.
#
# The PM moves this pin. Nothing schedules the review: it moves when a Go
# release or a lint failure requires it. `operator/.custom-gcl.yml` names the
# same version for the plugin build and is moved with it.
GOLANGCI_LINT_VERSION ?= v2.15.0

# golangci-lint is built from source at the version above, once for every
# checkout of the machine: the binary is kept in the user's cache, in a
# folder named for that version and the Go release that built it. The
# results cache is not shared (GOLANGCI_LINT_CACHE). The build goes to a
# folder of its own and the binary is moved into place, so two checkouts
# building at once each find a whole one.
GOLANGCI_LINT_HOME = $(or $(XDG_CACHE_HOME),$(HOME)/.cache)/garam/golangci-lint
GOLANGCI_LINT_GO = $(shell GOTOOLCHAIN=$(GOTOOLCHAIN) go env GOVERSION)

# $(call golangci-lint-install,<command run in the build folder "$$tmp">)
define golangci-lint-install
@set -e; mkdir -p "$(@D)"; tmp=$$(mktemp -d "$(@D)/.build-XXXXXX"); trap 'rm -rf "$$tmp"' EXIT; \
	echo "building golangci-lint $(GOLANGCI_LINT_VERSION) into $(@D)"; \
	GOBIN="$$tmp" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
	$(1) \
	mv -f "$$tmp/golangci-lint" "$@"
endef
