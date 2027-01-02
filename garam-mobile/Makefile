# garam-mobile — the app for iPhone and Android (ADR-0458). Its verbs
# are every module's (#1661); `make -C garam-mobile ci` is its gate and
# needs the Flutter SDK that pubspec.yaml names, and no device. The
# builds and the pictures are CI's (.github/workflows/ci.yml).

KIT := ../lib/design/src/assets/bot-characters
DART_SELECT = git ls-files --cached --others --exclude-standard -z -- '*.dart'
# What CI reads is a profile build: compiled as a release is, signed with
# the debug key, and not one that is handed out.
APK := build/app/outputs/flutter-apk/app-profile.apk
NO_UPLOAD_KEY := env -u GARAM_UPLOAD_KEYSTORE -u GARAM_UPLOAD_KEYSTORE_PASSWORD
DEMO_MARKER := garam-demo-data
# A string only remote use holds (lib/devices/remote_build.dart).
REMOTE_MARKER := sh.garam.mobile/device-keys
REMOTE := --dart-define=GARAM_REMOTE=true
SCANNER_MARKER := com/google/zxing/
# A manifest in an APK keeps its names as UTF-16 or UTF-8.
MANIFEST := unzip -p $(APK) AndroidManifest.xml | tr -d '\000'
CAMERA_MARKER := android.permission.CAMERA
PUSH_MARKER := com/google/firebase/
# Google sign-in, in every build, holds these three names under that
# package (play-services-basement). Any other one is Firebase.
SIGN_IN_FIREBASE := $(PUSH_MARKER)Firebase(ApiNotAvailableException|Exception|ExceptionMapper)
FIREBASE = unzip -p $(APK) 'classes*.dex' \
	| grep -ao '$(PUSH_MARKER)[A-Za-z0-9_/$$]*' \
	| grep -vxE '$(SIGN_IN_FIREBASE)'
AAB := build/app/outputs/bundle/release/app-release.aab

# Every build starts without what Flutter kept of the one before. A
# release or profile build links only the BoringSSL functions its entry
# point calls (ADR-0461), and Flutter does not link again for another
# one, so a build after it would miss functions and fail on the phone.
# A download a server refuses is asked for again after a wait; no other
# failure is run twice.
RETRY := $(CURDIR)/../tooling/ci/retry-refused.sh
FLUTTER_BUILD := rm -rf .dart_tool/flutter_build && $(RETRY) flutter build

.PHONY: ci assets install format lint test build gen check-gen
.PHONY: build-android check-android build-ios build-ios-demo shots shots-ios
.PHONY: build-keys-android check-keys-android check-keys-ios testing-android testing-ios

ci: install format lint check-gen test

# The character kit is lib/design's; it is copied, never committed.
assets:
	@mkdir -p assets/bot-characters/body assets/bot-characters/parts
	@cp $(KIT)/body/*.webp assets/bot-characters/body/
	@cp $(KIT)/parts/*.webp assets/bot-characters/parts/
	@echo "assets: $$(ls assets/bot-characters/*/*.webp | wc -l) character layers from lib/design"

install: assets
	flutter pub get --enforce-lockfile

format:
	@n=$$($(DART_SELECT) | tr -cd '\0' | wc -c); \
	echo "format: $$n Dart files, as git lists them (dart format)"; \
	test "$$n" -gt 0 || { echo 'format: nothing to check' >&2; exit 1; }
	$(DART_SELECT) | xargs -0 dart format --output=none --set-exit-if-changed

lint:
	@n=$$($(DART_SELECT) | tr -cd '\0' | wc -c); \
	echo "lint: $$n Dart files, as git lists them (flutter analyze)"; \
	test "$$n" -gt 0 || { echo 'lint: nothing to lint' >&2; exit 1; }
	flutter analyze

# What the app gives garam, which test/exchange_go_test.dart writes.
SEALED := $(CURDIR)/build/sealed.json

# `flutter test` prints its count and fails where test/ holds no test.
# lib/remote then opens what the app sealed. `go test` passes where -run
# names no test, so its own line is looked for.
test:
	rm -f $(SEALED)
	flutter test
	cd ../lib/remote && go test -count=1 -v . \
		-run '^TestOpen_WhatAnotherImplementationSealed$$' -sealed=$(SEALED) \
		| tee /dev/stderr | grep '^--- PASS: ' >/dev/null

# The colour tokens, from lib/design's stylesheet and the desktop's, and
# the icons, from the lucide-react that lib/design pins.
LUCIDE := pnpm --dir .. install --frozen-lockfile --filter @garam/design

gen:
	dart run tool/tokens.dart
	$(LUCIDE)
	node tool/lucide.mjs

check-gen:
	dart run tool/tokens.dart --check
	$(LUCIDE)
	node --test tool/lucide.test.mjs
	node tool/lucide.mjs --check

build: install
	$(FLUTTER_BUILD) apk --profile

# The release, signed with the upload key from the environment
# (android/app/build.gradle.kts); it fails without one.
build-android: install
	$(FLUTTER_BUILD) appbundle --release
	@ls -l $(AAB)
	@test -n "$$(unzip -Z1 $(AAB) 'base/lib/*/libapp.so')" \
		|| { echo 'build-android: the bundle holds no libapp.so' >&2; exit 1; }
	@! unzip -p $(AAB) 'base/lib/*/libapp.so' | grep -aqF $(DEMO_MARKER) \
		|| { echo 'build-android: the bundle holds the demo data' >&2; exit 1; }
	@! unzip -p $(AAB) 'base/lib/*/libapp.so' | grep -aqF $(REMOTE_MARKER) \
		|| { echo 'build-android: the bundle holds remote use' >&2; exit 1; }

# A release holds nothing of demo/. A build of the demo entry is read
# first, so that a search finding nothing is known to be able to find.
# Then a release asked for without the upload key is refused.
check-android: install
	$(FLUTTER_BUILD) apk --profile --target-platform android-arm64 -t demo/main.dart
	@unzip -p $(APK) lib/arm64-v8a/libapp.so | grep -aqF $(DEMO_MARKER) \
		|| { echo 'check-android: the demo build holds no $(DEMO_MARKER), so this check proves nothing' >&2; exit 1; }
	$(FLUTTER_BUILD) apk --profile --target-platform android-arm64
	@unzip -p $(APK) lib/arm64-v8a/libapp.so >build/libapp.so
	@test -s build/libapp.so || { echo 'check-android: the build holds no libapp.so' >&2; exit 1; }
	@! grep -aqF $(DEMO_MARKER) build/libapp.so \
		|| { echo 'check-android: the app holds the demo data' >&2; exit 1; }
	@echo "check-android: $$(wc -c <build/libapp.so) bytes of app code, none of them $(DEMO_MARKER)"
	@! grep -aqF $(REMOTE_MARKER) build/libapp.so \
		|| { echo 'check-android: the app holds remote use without the switch' >&2; exit 1; }
	$(FLUTTER_BUILD) apk --profile --target-platform android-arm64 $(REMOTE)
	@unzip -p $(APK) lib/arm64-v8a/libapp.so | grep -aqF $(REMOTE_MARKER) \
		|| { echo 'check-android: a build with the switch holds no $(REMOTE_MARKER), so this check proves nothing' >&2; exit 1; }
	@unzip -p $(APK) 'classes*.dex' | grep -aqF $(SCANNER_MARKER) \
		|| { echo 'check-android: a build with the switch holds no $(SCANNER_MARKER), so this check proves nothing' >&2; exit 1; }
	@$(MANIFEST) | grep -aqF $(CAMERA_MARKER) \
		|| { echo 'check-android: a build with the switch asks no $(CAMERA_MARKER), so this check proves nothing' >&2; exit 1; }
	@$(FIREBASE) | grep -q . \
		|| { echo 'check-android: a build with the switch holds no Firebase, so this check proves nothing' >&2; exit 1; }
	@$(MANIFEST) | grep -aqF sh.garam.mobile.PushStart \
		|| { echo 'check-android: a build with the switch starts no push, so this check proves nothing' >&2; exit 1; }
	@! $(MANIFEST) | grep -aqF FirebaseInitProvider \
		|| { echo 'check-android: Firebase begins by itself' >&2; exit 1; }
	@$(MANIFEST) | grep -aqF com.google.firebase \
		|| { echo 'check-android: the manifest of a build with the switch names no Firebase, so this check proves nothing' >&2; exit 1; }
	$(FLUTTER_BUILD) apk --profile --target-platform android-arm64
	@! unzip -p $(APK) 'classes*.dex' | grep -aqF $(SCANNER_MARKER) \
		|| { echo 'check-android: the app holds the code reader without the switch' >&2; exit 1; }
	@! $(MANIFEST) | grep -aqF $(CAMERA_MARKER) \
		|| { echo 'check-android: the app asks for the camera without the switch' >&2; exit 1; }
	@! $(FIREBASE) | grep -q . \
		|| { $(FIREBASE) | sort -u | head >&2; echo 'check-android: the app holds Firebase without the switch' >&2; exit 1; }
	@! $(MANIFEST) | grep -aqF com.google.firebase \
		|| { echo 'check-android: the manifest names Firebase without the switch' >&2; exit 1; }
	@echo 'check-android: no remote use without the switch'
	@if $(NO_UPLOAD_KEY) sh -c '$(FLUTTER_BUILD) apk --release --target-platform android-arm64' >build/unsigned.log 2>&1; \
		then echo 'check-android: a release was built without the upload key' >&2; exit 1; fi
	@grep -qF 'signed with the upload key' build/unsigned.log \
		|| { cat build/unsigned.log >&2; echo 'check-android: the release failed for another reason' >&2; exit 1; }
	@echo 'check-android: no release without the upload key'

# The test builds, with remote use and signed (tool/testing-*.sh), which
# .github/workflows/mobile-testing.yml alone runs, after `make install`.
# NUMBER is the build number.
testing-android:
	tool/testing-android.sh

testing-ios:
	tool/testing-ios.sh

# Unsigned: it shows the app compiles for a phone, and installs on none.
build-ios: install
	$(FLUTTER_BUILD) ios --release --no-codesign
	@test -z "$$(git status --porcelain -- '*Package.resolved')" \
		&& test -n "$$(git ls-files -- '*Package.resolved')" \
		|| { find ios -name Package.resolved -print -exec cat {} \; ; \
			echo 'build-ios: the Swift packages are not the ones committed' >&2; exit 1; }

build-ios-demo: install
	$(FLUTTER_BUILD) ios --simulator --debug -t demo/main.dart

# The device keys in the places of the system (lib/devices), which no test
# on a computer reaches: on the emulator adb reaches, and on an iPhone
# simulator.
# Exported, since a value written before $(FLUTTER_BUILD) reaches its
# first command alone and the build would hold no project.
build-keys-android: export GARAM_FIREBASE_CONFIG := $(CURDIR)/device/firebase.json
build-keys-android: install
	$(FLUTTER_BUILD) apk --profile --target-platform android-x64 -t device/main.dart $(REMOTE)

check-keys-android: build-keys-android
	device/android.sh $(APK)

check-keys-ios: install
	$(FLUTTER_BUILD) ios --simulator --debug -t device/main.dart
	device/ios.sh build/ios/iphonesimulator/Runner.app

# Pictures of the screens and their sizes beside the drawing's, into
# build/shots/.
shots: install
	flutter test shots/shots_test.dart

shots-ios: build-ios-demo
	tool/simulator-shots.sh build/ios/iphonesimulator/Runner.app build/simulator
