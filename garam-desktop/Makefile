# garam-desktop — the desktop app (ADR-0202): a Go core over the
# system's web view, and the page in frontend/ that it embeds. Its
# verbs are every module's (#1661); `make -C garam-desktop ci` is its
# gate. The core links WebKitGTK, so the gate needs the packages
# `system-deps` names, on a runner and on a developer's machine alike.

include ../tooling/make/go.mk

.PHONY: ci system-deps format lint test build

ci: system-deps format lint test build

# The packages Wails v3.1.0 links on Linux by default: GTK 4,
# WebKitGTK 6.0 and libsoup 3 (build tag gtk3 selects GTK 3 and
# WebKitGTK 4.1 instead, which the app does not use). On a runner the
# gate installs what is missing; elsewhere it names it.
SYSTEM_PACKAGES := build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev
PKG_CONFIG_MODULES := gtk4 webkitgtk-6.0 libsoup-3.0

system-deps:
	@if pkg-config --exists $(PKG_CONFIG_MODULES); then \
		echo 'system-deps: $(PKG_CONFIG_MODULES) found'; \
	elif test -n "$$CI"; then \
		sudo apt-get update -qq && sudo apt-get install -y -qq $(SYSTEM_PACKAGES) && echo 'system-deps: installed $(SYSTEM_PACKAGES)'; \
	else \
		echo 'system-deps: pkg-config finds none of $(PKG_CONFIG_MODULES) — install $(SYSTEM_PACKAGES)'; exit 1; \
	fi

format:
	$(go-format)

lint:
	$(go-vet)
	$(go-tidy-check)

test:
	$(go-test)

# The page is built first: the core embeds frontend/dist.
build:
	@$(MAKE) --no-print-directory -C frontend build
	$(go-build)
