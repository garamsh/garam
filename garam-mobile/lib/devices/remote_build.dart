/// The switch for remote use (ADR-0447) and what it turns on. No release
/// is built with it: a build asks by --dart-define=GARAM_REMOTE=true.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../host/link/carrier.dart';
import '../host/link/peer_state.dart';
import 'kept_list.dart';
import 'phone_keys.dart';

const remoteBuilt = bool.fromEnvironment('GARAM_REMOTE');

/// What the phone keeps of each PC.
PeerStore phonePeers() => FilePeerStore(PhoneKeys.stateDirectory);

/// Deletes it, once nothing carries what was sealed with it.
Future<void> forgetPeers() async {
  await Carrier.haltAll();
  await phonePeers().clear();
}

/// Forgets what this phone keeps as one of an account's devices: its keys,
/// whoever's they are, the list, and what it marked and kept for each PC.
Future<void> forgetPhone() async {
  try {
    await forgetList(SecureListStore(), const PhoneKeys('').destroy);
  } finally {
    await forgetPeers();
  }
}

/// Forgets which account garam last named, at each session's begin and end.
void forgetConfirmed() {
  unawaited(
    inListTurn(SecureListStore().unconfirm).catchError((Object error) {
      debugPrint('account not forgotten: ${error.runtimeType}');
    }),
  );
}

/// Adds what the Android build reads codes and is woken with to the app's
/// licences.
void registerRemoteLicences() {
  LicenseRegistry.addLicense(() async* {
    for (final (package, holder) in const [
      ('CameraX (androidx.camera)', 'The Android Open Source Project'),
      ('ZXing core', 'ZXing authors'),
      ('Firebase Cloud Messaging (com.google.firebase)', 'Google LLC'),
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
