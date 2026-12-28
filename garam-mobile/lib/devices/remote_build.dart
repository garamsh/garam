/// The switch for remote use (ADR-0447) and what it turns on. No release
/// is built with it: a build asks by --dart-define=GARAM_REMOTE=true.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../host/link/carrier.dart';
import '../host/link/peer_state.dart';
import '../settings/licences.dart';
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

/// Adds to the app's licences what only remote use brings: BoringSSL,
/// and on Android what reads codes and is woken.
void registerRemoteLicences() {
  addLicenceFile(const ['BoringSSL'], 'assets/licenses/boringssl.txt');
  if (defaultTargetPlatform == TargetPlatform.android) {
    addApacheLicences(const {
      'CameraX (androidx.camera)': 'The Android Open Source Project',
      'ZXing core': 'ZXing authors',
      'Firebase Cloud Messaging (com.google.firebase)': 'Google LLC',
    });
  }
}
