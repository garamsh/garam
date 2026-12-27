/// The switch for remote use (ADR-0447) and what it turns on. No release
/// is built with it: a build asks by --dart-define=GARAM_REMOTE=true.
library;

import 'kept_list.dart';
import 'phone_keys.dart';

const remoteBuilt = bool.fromEnvironment('GARAM_REMOTE');

/// Forgets what this phone keeps as one of an account's devices: its keys,
/// whoever's they are, and the list.
Future<void> forgetPhone() =>
    forgetList(SecureListStore(), const PhoneKeys('').destroy);
