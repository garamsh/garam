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

  /// No answer came to a request that may have made the account.
  unanswered,

  /// No answer came to a request that may have replaced the password.
  passwordUnsure,

  /// garam sends no mail.
  mailOff,

  /// garam takes what was typed for no address.
  notAddress,

  /// The address was added to the account too lately to reset its
  /// password.
  addedRecently,

  /// No account has the address. Nothing changed, and the code is still
  /// good.
  accountAbsent,

  /// The phone's clock is too far off for a proof of its key to be taken.
  clock,

  /// The username has an account.
  nameTaken,

  /// The code is wrong, spent or out of time.
  codeRejected,

  /// The address has an account already. Nothing changed, and the code is
  /// still good.
  accountExists,

  /// Only accounts made with a provider have the address. Nothing changed,
  /// and the code is still good.
  elsewhere,

  /// garam mails nothing to the address.
  mailSuppressed,

  /// What was typed has something garam takes in no name.
  notTaken,

  /// Another account than the one that was to sign in again.
  otherAccount,
}

class SignInRefused implements Exception {
  const SignInRefused(this.why, {this.accounts = const {}});
  final SignInRefusal why;

  /// The providers the address's accounts are signed in to with, where
  /// [why] is [SignInRefusal.elsewhere].
  final Set<SignInWith> accounts;

  @override
  String toString() => 'sign-in refused: ${why.name}';
}

/// A provider a person signs in with, by the name garam knows it by.
enum SignInWith { google, apple }

/// The ways in garam and this phone both have.
class Offers {
  const Offers({this.ways = const {}, this.email = false});

  final Set<SignInWith> ways;

  /// Whether an account is made with an address, by a code garam mails,
  /// rather than with a username.
  final bool email;
}

/// A code mailed to an address. What it takes to use it is held here
/// alone and goes with this object.
abstract interface class MailedCode {
  /// Spends [code] with [password]. With a [name] it makes the address's
  /// account and signs in; with none it replaces the password of the
  /// account the address has, signing every other device out. Throws
  /// [SignInRefused]. [separate] says the person was told of the accounts
  /// made with a provider and chose another.
  Future<void> use(
    String code, {
    required String password,
    String? name,
    bool separate = false,
  });
}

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

  /// Set from the moment a sign-out is pressed until it is done.
  bool get leaving;

  /// Signs in with a username or an email address. Throws
  /// [SignInRefused]. The password is sent once and kept nowhere.
  Future<void> signIn(String username, String password);

  /// The ways garam and this phone can both sign in. Throws
  /// [SignInRefused] where garam is not reached.
  Future<Offers> offers();

  /// Makes an account with a username, for a person who confirmed they are
  /// 14 or older, and signs in to it. Throws [SignInRefused].
  Future<void> register(String username, String password);

  /// Mails a code to [email]. Throws [SignInRefused].
  Future<MailedCode> mailCode(String email);

  /// Signs in with [way]. Answers null once signed in, and where the
  /// person gave up at the provider. Throws [SignInRefused]. [aged] says
  /// the age for a first sign-in, where the person has confirmed it and the
  /// terms already.
  Future<NewAccount?> signInWith(SignInWith way, {bool aged = false});

  /// Shows [page] of the deployment, in Korean where [korean].
  Future<void> read(LegalPage page, {required bool korean});

  Future<void> signOut();
}
