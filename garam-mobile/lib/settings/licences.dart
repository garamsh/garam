/// The licences the app's build does not gather: Flutter lists those of
/// the Dart packages and its engine, and nothing of a font or of what the
/// phone's own build links.
library;

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

/// Adds the text of the file under [asset] to the app's licences.
void addLicenceFile(List<String> names, String asset) {
  LicenseRegistry.addLicense(() async* {
    yield LicenseEntryWithLineBreaks(names, await rootBundle.loadString(asset));
  });
}

/// Adds each name, held by its holder, under the Apache License 2.0.
void addApacheLicences(Map<String, String> holders) {
  LicenseRegistry.addLicense(() async* {
    final license = await rootBundle.loadString(
      'assets/licenses/apache-2.0.txt',
    );
    for (final MapEntry(key: name, value: holder) in holders.entries) {
      yield LicenseEntryWithLineBreaks([name], 'Copyright $holder\n\n$license');
    }
  });
}

/// The Swift packages of ios/Runner.xcworkspace's Package.resolved, by
/// the names they are pinned under.
const iosLibraries = {
  'app-check': 'Google LLC',
  'appauth-ios': 'The AppAuth Authors',
  'googlesignin-ios': 'Google LLC',
  'googleutilities': 'Google LLC',
  'gtm-session-fetcher': 'Google LLC',
  'gtmappauth': 'Google LLC',
  'interop-ios-for-google-sdks': 'Google LLC',
  'promises': 'Google LLC',
};

/// What the plugins' Android builds link.
const androidLibraries = {
  'AndroidX (core, fragment, biometric, browser, datastore, preference)':
      'The Android Open Source Project',
  'AndroidX Credentials': 'The Android Open Source Project',
  'Kotlin and kotlinx.coroutines': 'JetBrains s.r.o. and contributors',
  'Tink': 'Google LLC',
};

/// Google's own, which the Android build links for signing in.
const _googleServices =
    'Google Play services (play-services-auth) and Google Identity '
    '(googleid)\n\n'
    'Copyright Google LLC\n\n'
    'Used under the Android Software Development Kit License Agreement: '
    'https://developer.android.com/studio/terms';

/// Adds what every build holds.
void registerLicences() {
  addLicenceFile(const ['Pretendard'], 'assets/fonts/OFL.txt');
  addLicenceFile(const ['Lucide'], 'assets/licenses/lucide.txt');
  switch (defaultTargetPlatform) {
    case TargetPlatform.iOS:
      addApacheLicences(iosLibraries);
    case TargetPlatform.android:
      addApacheLicences(androidLibraries);
      LicenseRegistry.addLicense(() async* {
        yield const LicenseEntryWithLineBreaks([
          'Google Play services',
        ], _googleServices);
      });
    default:
  }
}
