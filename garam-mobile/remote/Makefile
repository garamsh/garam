# garam-mobile/remote — what an owner's devices sign and seal, in Dart
# for the phone app (ADR-0461). Its verbs are every module's (#1661);
# `make -C garam-mobile/remote ci` is its gate and needs the Flutter SDK
# that garam-mobile/pubspec.yaml names, Go for lib/remote, and no device.

DART_SELECT = git ls-files --cached --others --exclude-standard -z -- '*.dart'
APP := ..
SEALED := $(CURDIR)/build/sealed.json
APK := $(APP)/build/app/outputs/flutter-apk/app-release.apk
CHECK := remote/device/main.dart
# The app builds no release without a key to sign it (../android). This
# check needs a release, so it makes a key that signs that one build.
KEY := $(CURDIR)/build/throwaway.p12
SIGNING := GARAM_UPLOAD_KEYSTORE=$(KEY) GARAM_UPLOAD_KEYSTORE_PASSWORD=throwaway \
	GARAM_UPLOAD_KEY_ALIAS=upload GARAM_UPLOAD_KEY_PASSWORD=throwaway
# What Flutter kept of earlier builds. A release links only the functions
# its entry point calls, and Flutter does not link again for a second
# entry point: it looks for a change in the list of the one built before.
BUILT := $(APP)/.dart_tool/flutter_build

.PHONY: ci install format lint test build-check-android check-android check-ios

# As ../Makefile: a refused download is asked for again after a wait.
RETRY := $(CURDIR)/../../tooling/ci/retry-refused.sh

ci: install format lint test

install:
	flutter pub get --enforce-lockfile

format:
	@n=$$($(DART_SELECT) | tr -cd '\0' | wc -c); \
	echo "format: $$n Dart files, as git lists them (dart format)"; \
	test "$$n" -gt 0 || { echo 'format: nothing to check' >&2; exit 1; }
	$(DART_SELECT) | xargs -0 dart format --output=none --set-exit-if-changed

lint:
	@n=$$($(DART_SELECT) | tr -cd '\0' | wc -c); \
	echo "lint: $$n Dart files, as git lists them (dart analyze)"; \
	test "$$n" -gt 0 || { echo 'lint: nothing to lint' >&2; exit 1; }
	dart analyze --fatal-infos

# `dart test` prints its count and fails where test/ holds no test. It
# reads what lib/remote sealed, and writes $(SEALED) for lib/remote to
# open. `go test` passes where -run names no test, so its own line is
# looked for.
test:
	rm -f $(SEALED)
	dart test
	cd ../../lib/remote && go test -count=1 -v . \
		-run '^TestOpen_WhatAnotherImplementationSealed$$' -sealed=$(SEALED) \
		| tee /dev/stderr | grep '^--- PASS: ' >/dev/null

# A release for the emulator adb reaches: the build that drops what the
# app does not call from BoringSSL. $(APP) installs first, as the build
# reads its assets.
build-check-android:
	$(MAKE) -C $(APP) install
	rm -rf $(BUILT) $(KEY)
	mkdir -p $(dir $(KEY))
	keytool -genkeypair -keystore $(KEY) -storetype PKCS12 -storepass throwaway \
		-alias upload -keyalg RSA -keysize 2048 -validity 1 -dname CN=check
	cd $(APP) && $(SIGNING) $(RETRY) flutter build apk --release --target-platform android-x64 -t $(CHECK); \
		built=$$?; rm -f $(KEY); exit $$built

check-android: build-check-android
	device/android.sh $(APK)

# The simulator runs no release build, so a release for a phone is read
# for BoringSSL's code besides, whose functions `boring` names with
# bssl_dart_ before their own.
check-ios:
	$(MAKE) -C $(APP) install
	cd $(APP) && flutter build ios --simulator --debug -t $(CHECK)
	device/ios.sh $(APP)/build/ios/iphonesimulator/Runner.app
	rm -rf $(BUILT)
	cd $(APP) && flutter build ios --release --no-codesign -t $(CHECK)
	@found=$$(for one in $(APP)/build/ios/iphoneos/Runner.app/Frameworks/*.framework; do \
		nm -gU "$$one/$$(basename "$$one" .framework)" 2>/dev/null | grep -q ' _bssl_dart_X25519$$' && basename "$$one"; done); \
	test -n "$$found" || { echo 'check-ios: no framework of the release has X25519' >&2; exit 1; }; \
	echo "check-ios: the release has BoringSSL in $$found"
