# garam-mobile — the app for iPhone and Android (ADR-0458). Its verbs
# are every module's (#1661); `make -C garam-mobile ci` is its gate and
# needs the Flutter SDK that pubspec.yaml names, and no device. The
# builds and the pictures are CI's (.github/workflows/ci.yml).

KIT := ../lib/design/src/assets/bot-characters
DART_SELECT = git ls-files --cached --others --exclude-standard -z -- '*.dart'
APK := build/app/outputs/flutter-apk/app-release.apk
DEMO_MARKER := garam-demo-data

.PHONY: ci assets install format lint test build gen check-gen
.PHONY: build-android check-android build-ios build-ios-demo shots shots-ios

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

# `flutter test` prints its count and fails where test/ holds no test.
test:
	flutter test

# The colour tokens, from lib/design's stylesheet and the desktop's.
gen:
	dart run tool/tokens.dart

check-gen:
	dart run tool/tokens.dart --check

build: build-android

build-android: install
	flutter build apk --release
	@ls -l $(APK)

# The release holds nothing of demo/. A build of the demo entry is read
# first, so that a search finding nothing is known to be able to find.
check-android: install
	flutter build apk --release --target-platform android-arm64 -t demo/main.dart
	@unzip -p $(APK) lib/arm64-v8a/libapp.so | grep -aqF $(DEMO_MARKER) \
		|| { echo 'check-android: the demo build holds no $(DEMO_MARKER), so this check proves nothing' >&2; exit 1; }
	flutter build apk --release --target-platform android-arm64
	@unzip -p $(APK) lib/arm64-v8a/libapp.so >build/libapp.so
	@test -s build/libapp.so || { echo 'check-android: the release holds no libapp.so' >&2; exit 1; }
	@! grep -aqF $(DEMO_MARKER) build/libapp.so \
		|| { echo 'check-android: the release build holds the demo data' >&2; exit 1; }
	@echo "check-android: $$(wc -c <build/libapp.so) bytes of release code, none of them $(DEMO_MARKER)"

# Unsigned: it shows the app compiles for a phone, and installs on none.
build-ios: install
	flutter build ios --release --no-codesign

build-ios-demo: install
	flutter build ios --simulator --debug -t demo/main.dart

# Pictures of the screens and their sizes beside the drawing's, into
# build/shots/.
shots: install
	flutter test shots/shots_test.dart

shots-ios: build-ios-demo
	tool/simulator-shots.sh build/ios/iphonesimulator/Runner.app build/simulator
