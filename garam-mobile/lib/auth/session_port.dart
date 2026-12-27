import 'package:flutter/foundation.dart';

/// Why garam opened no session.
enum SignInRefusal {
  /// A wrong password, or a name no account holds: garam says which of
  /// the two to nobody.
  wrong,
  tooMany,

  /// The account is being erased.
  erasing,

  /// A sign-in with a provider did not finish, or what it gave is no
  /// longer taken.
  expired,

  /// garam was not reached, or answered something else.
  unreachable,

  /// The phone's clock is too far off for a proof of its key to be taken.
  clock,
}

class SignInRefused implements Exception {
  const SignInRefused(this.why);
  final SignInRefusal why;

  @override
  String toString() => 'sign-in refused: ${why.name}';
}

/// A provider a person signs in with, by the name garam knows it by.
enum SignInWith { google, apple }

/// The pages a person can read before an account is made.
enum LegalPage { privacy, terms }

/// A sign-in that opened nothing because no account is there yet. What
/// the provider gave is held here alone and goes with this object.
abstract interface class NewAccount {
  /// What the provider calls the person, where it said.
  String? get name;

  /// Makes the account for a person who confirmed they are 14 or older,
  /// and signs in to it. Throws [SignInRefused].
  Future<void> create();
}

/// The session of the person on this phone, as the screens see it.
abstract interface class SessionPort implements Listenable {
  /// Null until the phone has told whether it keeps a session.
  bool? get signedIn;

  /// Signs in with a username or an email address. Throws
  /// [SignInRefused]. The password is sent once and kept nowhere.
  Future<void> signIn(String username, String password);

  /// The providers garam and this phone can both sign in with. Throws
  /// [SignInRefused] where garam is not reached.
  Future<Set<SignInWith>> offers();

  /// Signs in with [way]. Answers null once signed in, and where the
  /// person gave up at the provider. Throws [SignInRefused].
  Future<NewAccount?> signInWith(SignInWith way);

  /// Shows [page] of the deployment, in Korean where [korean].
  Future<void> read(LegalPage page, {required bool korean});

  Future<void> signOut();
}
