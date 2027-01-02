# The entry points of garam's Linux (docs/convention/ci.md §One entry
# point per task). They run on Ubuntu; `build` needs root, mmdebstrap,
# squashfs-tools, cryptsetup-bin, cpio, gpg, xz and zstd, and `test`
# needs Go, KVM and QEMU, and `test-boot`, which starts the system once
# by emulating its processor, Go and QEMU. SNAPSHOT builds from that
# date in place of the one written down. `check` holds the keys of the
# base, the signing and publishing of the list, and the plan of a run,
# to what they refuse.
SNAPSHOT ?=
# The address the packages' sources are published at, which <out>/source/sources says.
SOURCES ?= https://dl.garam.sh/garam/linux-system/sources
OUT ?= out
TEST_DISK ?= $(OUT)/test-disk.img

# The version the programs of a test say.
VERSION ?= 0.0.0-dev
ARCH ?= $(shell dpkg --print-architecture)

.PHONY: build reproducible programs test-disk test test-engines test-boot check

build:
	sudo SOURCES=$(SOURCES) ./build.sh $(OUT) $(SNAPSHOT)
	sudo chown -R "$$(id -u):$$(id -g)" $(OUT)

# The same inputs make the same files: a second build, compared with the one in OUT.
reproducible:
	sudo SOURCES=$(SOURCES) ./build.sh $(OUT)/again $(SNAPSHOT)
	cd $(OUT) && sha256sum macos/* windows/* source/* >sums && cd again && sha256sum -c ../sums
	sudo rm -rf $(OUT)/again

check:
	./test/keys.sh
	./test/list.sh
	./test/sources.sh
	./test/record.sh
	./test/plan.sh

# The image of garam's programs, made twice to see that the same commit makes the same files, signed with
# a key of the test's own and held to it by the code the app holds it with.
programs:
	rm -rf $(OUT)/programs $(OUT)/programs-again
	./programs.sh $(OUT)/programs $(VERSION) $(ARCH)
	./programs.sh $(OUT)/programs-again $(VERSION) $(ARCH)
	diff -r $(OUT)/programs $(OUT)/programs-again
	rm -rf $(OUT)/programs-again
	./test/sign.sh $(OUT)/programs $(VERSION) $(ARCH)

test-disk:
	./test/make-disk.sh $(TEST_DISK)

test: test-disk programs
	GARAM_PROGRAMS=$(abspath $(OUT)/programs) ./test/run.sh $(OUT)/macos $(TEST_DISK)

# Every shared library an engine the daemon fetches needs is in the system (ADR-0502). It fetches each
# engine from its maker, for this machine's architecture, and keeps none of it.
test-engines:
	cd ../../bot && GARAM_LINUX_SYSTEM=$(abspath $(OUT)/windows/system.tar.zst) \
		go test -count=1 -run TestTheSystemHoldsWhatTheEnginesNeed ./internal/engines

# The emulated machine is turned off by its power button, as a Mac's
# holder does it.
test-boot: programs
	GARAM_TEST_BOOT_ONLY=1 ./test/make-disk.sh $(OUT)/boot-disk.img
	GARAM_PROGRAMS=$(abspath $(OUT)/programs) GARAM_KEY=$$(od -A n -t x1 -v -N 64 /dev/urandom | tr -d ' \n') \
		GARAM_VM_ACCEL=tcg GARAM_POWER_BUTTON=1 ./test/boot.sh pass $(OUT)/macos $(OUT)/boot-disk.img
