/// The switch for remote use (ADR-0447) and what it turns on. No release
/// is built with it: a build asks by --dart-define=GARAM_REMOTE=true.
library;

import 'package:flutter/foundation.dart';

import 'kept_list.dart';
import 'phone_keys.dart';

const remoteBuilt = bool.fromEnvironment('GARAM_REMOTE');

/// Forgets what this phone keeps as one of an account's devices: its keys,
/// whoever's they are, and the list.
Future<void> forgetPhone() =>
    forgetList(SecureListStore(), const PhoneKeys('').destroy);

/// Adds what the Android build reads codes with to the app's licences.
void registerScannerLicences() {
  LicenseRegistry.addLicense(() async* {
    for (final (package, holder) in const [
      ('CameraX (androidx.camera)', 'The Android Open Source Project'),
      ('ZXing core', 'ZXing authors'),
    ]) {
      yield LicenseEntryWithLineBreaks(
        [package],
        'Copyright $holder\n\n'
        'Licensed under the Apache License, Version 2.0. You may obtain a '
        'copy of the License at http://www.apache.org/licenses/LICENSE-2.0',
      );
    }
  });
}
