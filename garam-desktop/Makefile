# garam-desktop — the desktop app (ADR-0202): a Go core over the
# system's web view, and the page in frontend/ that it embeds. Its
# verbs are every module's (#1661); `make -C garam-desktop ci` is its
# gate. The core links WebKitGTK, so the gate needs the packages
# `system-deps` names, on a runner and on a developer's machine alike.

include ../tooling/make/go.mk
include ../tooling/make/test-images.mk

# `make -C garam-desktop package VERSION=<semver>` builds the .deb, the
# .rpm, the Arch package and the AppImage into packaging/out/dist/
# (ADR-0202 §8). It is no part of `ci`: the root's `packages-check`,
# which the packages job of .github/workflows/ci.yml runs, takes its
# steps one by one. Nothing uploads what it builds: distribution waits
# for the owner's decision.

.PHONY: ci system-deps format lint vet-cross test build gen check-gen package package-deps test-package-arch
.PHONY: package-build package-linux package-appimage install-rpm install-arch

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

lint: vet-cross
	$(go-vet)
	$(go-tidy-check)

# The app ships for Windows and macOS too, so the core is vetted for
# each (#2659). Neither real build needs purego, but a darwin build
# links Wails' web view through cgo, which a Linux runner cannot
# cross-compile, so that vet runs as purego, the build gen uses. It
# therefore cannot see the cgo files macOS builds: those are checked
# on a Mac (verify-on-pc).
vet-cross:
	$(call go-vet-cross,windows)
	$(call go-vet-cross,darwin,-tags purego)

test:
	$(go-test)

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
	CGO_ENABLED=0 $(call WAILS3,-tags purego) generate bindings -ts -i -noevents -f '-tags purego' -d $(BINDINGS) ./cmd/garam-desktop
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
DIST := $(OUT)/dist
APPIMAGE := $(DIST)/garam-desktop-x86_64.AppImage
APPDIR := $(OUT)/appimage/garam-desktop-x86_64.AppDir

# No bot proposes a bump of nfpm, linuxdeploy or the AppImage runtime
# and no scheduled review is named, so they are the PM's to move. The
# digests of the two downloads are the ones GitHub lists for the
# release's asset. The Fedora and Arch test images, which the .rpm and
# the Arch package are installed in, are in
# tooling/make/test-images.mk, which records the same for them.
NFPM := go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
LINUXDEPLOY_URL := https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-x86_64.AppImage
LINUXDEPLOY_SHA256 := c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d
RUNTIME_URL := https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64
RUNTIME_SHA256 := 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
# What AppImageUpdate reads to find a newer release (ADR-0202 §8).
UPDATE_INFORMATION := gh-releases-zsync|garamsh|garam|latest|garam-desktop-x86_64.AppImage.zsync

# What packaging needs beyond the build: rpm reads the .rpm back,
# bsdtar the Arch package, and linuxdeploy's GTK plugin reads the
# pixbuf loaders and GLib schemas.
PACKAGE_PACKAGES := rpm file libarchive-tools librsvg2-dev libglib2.0-bin

package-deps:
	@if test -n "$$CI"; then \
		$(REPO_ROOT)/tooling/ci/apt-install.sh $(SYSTEM_PACKAGES) $(PACKAGE_PACKAGES) && echo 'package-deps: installed $(SYSTEM_PACKAGES) $(PACKAGE_PACKAGES)'; \
	else \
		$(MAKE) --no-print-directory system-deps && \
		echo 'package-deps: needs $(PACKAGE_PACKAGES), not checked outside CI'; \
	fi

# fetch <url> <sha256> <file>
fetch = curl -fsSL -o '$(3)' '$(1)' && echo '$(2)  $(3)' | sha256sum -c - && chmod +x '$(3)'

# The binary is built as Wails' own Linux build does it: the
# `production` tag leaves out the development server and tools. sluice,
# the egress gateway the app runs (garam-bot ADR 0096 decision 5), is
# built from the release go.mod names as a tool, the one whose
# egressapi and sealed modules the app links, as that release builds
# its own: static, trimmed, with no VCS stamp. The `garam` bundle takes
# both binaries from here (the root's `package-files`).
package-build: package-deps
	mkdir -p $(OUT)
	@$(MAKE) --no-print-directory -C frontend install
	@$(MAKE) --no-print-directory -C frontend build
	go build -tags production -trimpath -buildvcs=false -ldflags='-w -s -X github.com/garamsh/garam/garam-desktop/internal/app.Version=$(VERSION)' -o $(OUT)/garam-desktop ./cmd/garam-desktop
	CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags='-s -w' -o $(OUT)/sluice github.com/garamsh/sluice/cmd/sluice
	cp packaging/garam-desktop.svg $(OUT)/garam-desktop.svg

# The steps of `package` after the build. Each works on what
# `package-build` left, so none builds it again. package-linux empties
# the packages' folder and goes first; the others can run side by side.
package: package-build
	@$(MAKE) --no-print-directory package-linux
	@$(MAKE) --no-print-directory package-appimage
	@if test -n "$$CI"; then $(MAKE) --no-print-directory install-rpm; fi
	@echo 'package: $(VERSION)' && ls -l $(DIST)

# Each artifact is read back: its metadata, and the files it holds. On a
# runner the .deb is installed, and ldd then names no library as
# missing.
package-linux:
	rm -rf $(DIST)
	mkdir -p $(DIST)
	VERSION='$(VERSION)' $(NFPM) package --config packaging/nfpm.yaml --packager deb --target '$(DIST)/garam-desktop_$(VERSION)_amd64.deb'
	VERSION='$(VERSION)' $(NFPM) package --config packaging/nfpm.yaml --packager rpm --target '$(DIST)/garam-desktop-$(VERSION).x86_64.rpm'
	VERSION='$(VERSION)' $(NFPM) package --config packaging/nfpm.yaml --packager archlinux --target '$(DIST)/garam-desktop-$(VERSION)-x86_64.pkg.tar.zst'
	dpkg-deb --info '$(DIST)/garam-desktop_$(VERSION)_amd64.deb'
	dpkg-deb --contents '$(DIST)/garam-desktop_$(VERSION)_amd64.deb'
	rpm -qp --info --requires --list '$(DIST)/garam-desktop-$(VERSION).x86_64.rpm'
	bsdtar -xOf '$(DIST)/garam-desktop-$(VERSION)-x86_64.pkg.tar.zst' .PKGINFO
	bsdtar -tf '$(DIST)/garam-desktop-$(VERSION)-x86_64.pkg.tar.zst'
	@if test -n "$$CI"; then \
		sudo apt-get install -y -qq './$(DIST)/garam-desktop_$(VERSION)_amd64.deb' && \
		libs="$$(ldd /usr/bin/garam-desktop)" && ! echo "$$libs" | grep 'not found' && \
		echo 'package: the .deb installs'; \
	fi

package-appimage:
	rm -rf $(OUT)/appimage
	mkdir -p $(OUT)/appimage
	$(call fetch,$(LINUXDEPLOY_URL),$(LINUXDEPLOY_SHA256),$(OUT)/appimage/linuxdeploy-x86_64.AppImage)
	$(call fetch,$(RUNTIME_URL),$(RUNTIME_SHA256),$(OUT)/appimage/runtime-x86_64)
	LDAI_RUNTIME_FILE='$(CURDIR)/$(OUT)/appimage/runtime-x86_64' LDAI_UPDATE_INFORMATION='$(UPDATE_INFORMATION)' \
		$(WAILS3) generate appimage -binary $(OUT)/garam-desktop -icon $(OUT)/garam-desktop.svg \
		-desktopfile packaging/garam-desktop.desktop -outputdir $(DIST) -builddir $(OUT)/appimage
	@# wails3 lays the AppDir out from the app's binary alone, and leaves
	@# it in the build folder: sluice is put in it, and the AppImage and
	@# its .zsync are packed again from it as wails3's last step packs
	@# them, with the same linuxdeploy, runtime and update information.
	install -D -m 0755 $(OUT)/sluice $(APPDIR)/usr/lib/garam/sluice
	cd $(OUT)/appimage && OUTPUT=garam-desktop-x86_64.AppImage NO_STRIP=1 \
		LDAI_RUNTIME_FILE='$(CURDIR)/$(OUT)/appimage/runtime-x86_64' LDAI_UPDATE_INFORMATION='$(UPDATE_INFORMATION)' \
		./linuxdeploy-x86_64.AppImage --appimage-extract-and-run --appdir garam-desktop-x86_64.AppDir --output appimage
	mv $(OUT)/appimage/garam-desktop-x86_64.AppImage $(APPIMAGE)
	cp $(OUT)/appimage/garam-desktop-x86_64.AppImage.zsync $(DIST)/
	test "$$($(APPIMAGE) --appimage-updateinformation)" = '$(UPDATE_INFORMATION)'
	cd $(OUT)/appimage && ../dist/garam-desktop-x86_64.AppImage --appimage-extract >/dev/null && \
		test -x squashfs-root/usr/bin/garam-desktop && test -x squashfs-root/usr/lib/garam/sluice && \
		find squashfs-root -name WebKitNetworkProcess | grep .

# Installs the .rpm in a Fedora container; ldd then names no library as
# missing.
install-rpm:
	docker run --rm -v '$(CURDIR)/$(DIST):/dist:ro' $(FEDORA_TEST_IMAGE) sh -ec \
		'dnf install -y -q $(DNF_NET) /dist/garam-desktop-$(VERSION).x86_64.rpm; libs="$$(ldd /usr/bin/garam-desktop)"; ! echo "$$libs" | grep "not found"'
	@echo 'package: the .rpm installs on $(FEDORA_TEST_IMAGE)'

# Installs the Arch package in an unprivileged container that runs no
# systemd and runs packaging/test/install-arch.sh there. A privileged
# Arch container, or systemd inside one, crashed this host (sauce,
# 2026-12-08), and neither is needed to install with pacman and read
# the files and the desktop entry. It is not part of `make ci` either.
test-package-arch: package
	@$(MAKE) --no-print-directory install-arch

install-arch:
	@package=$$(cd $(DIST) && ls *.pkg.tar.zst); \
	docker run --rm \
		-v '$(CURDIR)/$(DIST):/packages:ro' -v '$(CURDIR)/packaging/test:/test:ro' \
		$(ARCH_TEST_IMAGE) /test/install-arch.sh "/packages/$$package"
