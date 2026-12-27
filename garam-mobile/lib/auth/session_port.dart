import 'package:flutter/foundation.dart';

/// Why garam opened no session.
enum SignInRefusal {
  /// A wrong password, or a name no account holds: garam says which of
  /// the two to nobody.
  wrong,
  tooMany,

  /// The account is being erased.
  erasing,

  /// garam was not reached, or answered something else.
  unreachable,
}

class SignInRefused implements Exception {
  const SignInRefused(this.why);
  final SignInRefusal why;

  @override
  String toString() => 'sign-in refused: ${why.name}';
}

/// The session of the person on this phone, as the screens see it.
abstract interface class SessionPort implements Listenable {
  /// Null until the phone has told whether it keeps a session.
  bool? get signedIn;

  /// Signs in with a username or an email address. Throws
  /// [SignInRefused]. The password is sent once and kept nowhere.
  Future<void> signIn(String username, String password);

  Future<void> signOut();
}
