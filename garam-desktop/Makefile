# garam-desktop — the desktop app (ADR-0202): a Go core over the
# system's web view, and the page in frontend/ that it embeds. Its
# verbs are every module's (#1661); `make -C garam-desktop ci` is its
# gate. The core links WebKitGTK, so the gate needs the packages
# `system-deps` names, on a runner and on a developer's machine alike.

include ../tooling/make/go.mk

# The app is packaged by the root's `make package`, in the `garam`
# package (ADR-0465); `package-build` here makes its programs.

.PHONY: check-release ci system-deps format lint vet-cross vet-remote test check-os build gen check-gen package-deps package-build

ci: system-deps format lint test build check-gen

# The last two lines of packages are what the fileserve scenario runs
# the web view with: a virtual display, a session bus of its own and the
# decoders of the videos it plays.
#
# The packages Wails v3.1.0 links on Linux by default: GTK 4,
# WebKitGTK 6.0 and libsoup 3 (build tag gtk3 selects GTK 3 and
# WebKitGTK 4.1 instead, which the app does not use). On a runner the
# gate installs what is missing. Elsewhere it names it, and stops only
# where the core cannot be built: without the scenario's packages that
# scenario skips.
SYSTEM_PACKAGES := build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev \
	xvfb dbus-daemon \
	gstreamer1.0-plugins-good gstreamer1.0-libav
PKG_CONFIG_MODULES := gtk4 webkitgtk-6.0 libsoup-3.0
TEST_COMMANDS := Xvfb dbus-run-session
TEST_PLUGINS := isomp4 matroska vpx
# Any one of these decodes the scenario's H.264.
H264_PLUGINS := libav openh264 nvcodec va

system-deps:
	@missing=''; \
	for c in $(TEST_COMMANDS); do command -v $$c >/dev/null || missing="$$missing $$c"; done; \
	for p in $(TEST_PLUGINS); do \
		find /usr/lib /usr/lib64 -path "*/gstreamer-1.0/libgst$$p.so" 2>/dev/null | grep -q . || missing="$$missing libgst$$p.so"; \
	done; \
	h264=''; for p in $(H264_PLUGINS); do \
		find /usr/lib /usr/lib64 -path "*/gstreamer-1.0/libgst$$p.so" 2>/dev/null | grep -q . && h264=found; \
	done; \
	test -n "$$h264" || missing="$$missing an-H.264-decoder"; \
	pkg-config --exists $(PKG_CONFIG_MODULES) || missing="$$missing $(PKG_CONFIG_MODULES)"; \
	if test -z "$$missing"; then \
		echo 'system-deps: all found'; \
	elif test -n "$$CI"; then \
		$(REPO_ROOT)/tooling/ci/apt-install.sh $(SYSTEM_PACKAGES) && echo 'system-deps: installed $(SYSTEM_PACKAGES)'; \
	elif pkg-config --exists $(PKG_CONFIG_MODULES); then \
		echo "system-deps: missing$$missing — the web view scenario skips; install $(SYSTEM_PACKAGES)"; \
	else \
		echo "system-deps: missing$$missing — install $(SYSTEM_PACKAGES)"; exit 1; \
	fi

format:
	$(go-format)

lint: vet-cross vet-remote
	$(go-vet)
	$(go-tidy-check)

# Remote use is built only with this tag, which no release is built
# with. The files under it are vetted here and tested by test, since
# nothing else in the gate compiles them.
REMOTE_TAG := garam_remote
vet-remote:
	go vet -tags $(REMOTE_TAG) ./cmd/garam-desktop

# The app ships for Windows and macOS too, so the core is vetted for
# each (#2659). Neither real build needs purego, but a darwin build
# links Wails' web view through cgo, which a Linux runner cannot
# cross-compile, so that vet runs as purego, the build gen uses. It
# therefore cannot see the cgo files macOS builds: check-os builds those
# on a Mac.
vet-cross:
	$(call go-vet-cross,windows)
	$(call go-vet-cross,darwin,-tags purego)

# internal/participant reads a file of lib/design, outside the module,
# and internal/remote/pkexec files of packaging/, so they run whatever
# the cache holds (go.mk).
test:
	$(go-test)
	@go test -count=1 ./internal/participant/
	@go test -count=1 ./internal/remote/pkexec/
	go test -tags $(REMOTE_TAG) ./cmd/garam-desktop

# What macOS and Windows do of their own is tested, built and started on
# one of them, which CI's desktop-macos and desktop-windows jobs do by the
# script itself, a Windows runner having no make.
check-os:
	@$(MAKE) --no-print-directory -C frontend build
	@cd $(REPO_ROOT) && tooling/ci/desktop-os.sh

# The page is built first: the core embeds frontend/dist.
build:
	@$(MAKE) --no-print-directory -C frontend build
	$(go-build)

# The wails3 command go.mod pins, built with the go flags $(1).
WAILS3 = go run $(1) github.com/wailsapp/wails/v3/cmd/wails3@$$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)

# The page's typed bindings to the services cmd/garam-desktop binds
# (#2425): a module per service and the TypeScript interfaces of what
# they take and answer, committed under frontend/bindings/. The
# generator only reads the Go packages, so it and they build as
# purego, which needs no GTK or WebKitGTK to generate.
BINDINGS := frontend/bindings

# The Yjs bundle engine/ builds, which the core's documents embed
# (ADR-0228), read from its config.
ENGINE := $(shell sed -n 's|.*outfile: "\.\./\(.*\)".*|\1|p' engine/build.mjs)

gen:
	CGO_ENABLED=0 $(call WAILS3,-tags purego) generate bindings -ts -i -noevents -f '-tags purego,$(REMOTE_TAG)' -d $(BINDINGS) ./cmd/garam-desktop
	@$(MAKE) --no-print-directory -C engine build

# check-gen fails, naming what differs, when the committed bindings or
# Yjs bundle are not what the generators write.
check-gen:
	@test -d '$(BINDINGS)' || { echo 'check-gen: $(BINDINGS) is missing — run make -C garam-desktop gen'; exit 1; }
	@$(MAKE) --no-print-directory gen
	@out="$$(git status --porcelain -- $(BINDINGS) $(ENGINE))"; \
		test -z "$$out" || { echo "check-gen: the committed bindings or Yjs bundle are not what the generators write — run make -C garam-desktop gen and commit:"; echo "$$out"; git diff --stat -- $(BINDINGS) $(ENGINE); exit 1; }
	@echo "check-gen: the $$(git ls-files -- $(BINDINGS) | wc -l) files under $(BINDINGS) and $(ENGINE) are what the generators write"

VERSION ?= 0.0.0-dev
OUT := packaging/out

# What the `garam` package needs beyond the build: rpm reads the .rpm
# back and bsdtar the Arch package.
PACKAGE_PACKAGES := rpm libarchive-tools

package-deps:
	@if test -n "$$CI"; then \
		$(REPO_ROOT)/tooling/ci/apt-install.sh $(SYSTEM_PACKAGES) $(PACKAGE_PACKAGES) && echo 'package-deps: installed $(SYSTEM_PACKAGES) $(PACKAGE_PACKAGES)'; \
	else \
		$(MAKE) --no-print-directory system-deps && \
		echo 'package-deps: needs $(PACKAGE_PACKAGES), not checked outside CI'; \
	fi

# The binary is built as Wails' own Linux build does it: the
# `production` tag leaves out the development server and tools. sluice,
# the egress gateway the app runs (garam-bot ADR 0096 decision 5), is
# built from the release go.mod names as a tool, the one whose
# egressapi and sealed modules the app links, as that release builds
# its own: static, trimmed, with no VCS stamp and with its release's tag,
# by which the app knows that they are one. The `garam` bundle takes
# both binaries from here (the root's `package-files`).
package-build: package-deps
	mkdir -p $(OUT)
	@$(MAKE) --no-print-directory -C frontend install
	@$(MAKE) --no-print-directory -C frontend build
	go build -tags production -trimpath -buildvcs=false -ldflags='-w -s -X github.com/garamsh/garam/garam-desktop/internal/app.Version=$(VERSION)' -o $(OUT)/garam-desktop ./cmd/garam-desktop
	CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$$(go list -m -f '{{.Version}}' github.com/garamsh/sluice)" -o $(OUT)/sluice github.com/garamsh/sluice/cmd/sluice
	@$(MAKE) --no-print-directory check-release

# A release has nothing of remote use. A build with the tag is read
# first, so that a search finding nothing is known to be able to find.
# REMOTE_MARKS are the switch's marker, and the packages and the bound
# service only that build links.
REMOTE_MARKS := garam-remote-switched-on internal/remote/pkexec. internal/remote/keyring. RemoteScreenService
check-release:
	go build -tags 'production $(REMOTE_TAG)' -trimpath -buildvcs=false -ldflags='-w -s' -o $(OUT)/with-remote ./cmd/garam-desktop
	@test -f $(OUT)/garam-desktop \
		|| { echo "check-release: there is no release build at $(OUT)/garam-desktop to read" >&2; exit 1; }
	@for mark in $(REMOTE_MARKS); do \
		grep -aqF "$$mark" $(OUT)/with-remote \
			|| { echo "check-release: the build with $(REMOTE_TAG) holds no $$mark, so this check proves nothing" >&2; exit 1; }; \
		! grep -aqF "$$mark" $(OUT)/garam-desktop \
			|| { echo "check-release: the release holds $$mark" >&2; exit 1; }; \
	done
	@rm $(OUT)/with-remote
	@echo 'check-release: the release has nothing of remote use'
