import '../auth/session_port.dart';
import '../deletion/deletion_port.dart';
import 'sessions_port.dart';

/// One way the account signs in.
class SignInMethod {
  const SignInMethod(this.kind, {this.current = false});

  /// The name garam knows it by: `google`, `apple`, `email`, `username`
  /// or one added since this build.
  final String kind;

  /// Whether the session of this phone came by it.
  final bool current;
}

/// The ways of the account signed in, the oldest first.
class SignInMethods {
  const SignInMethods({required this.nickname, this.ways = const []});

  final String nickname;
  final List<SignInMethod> ways;
}

/// Why garam did not do what was asked of a way (ADR-0462 of
/// garam-server).
enum MethodRefusal {
  /// The person signed in too long ago to change the ways.
  signInAgain,

  /// The session came by the way that was to go.
  otherWay,

  /// The session came by a way added too lately to take off an older one.
  addedRecently,

  /// It is the account's only way.
  last,

  /// The address is none that garam mails.
  notAddress,

  /// The way to add leads to another account.
  elsewhere,

  /// The account has a way of the kind already.
  exists,

  /// What the provider gave was not taken, or it did not finish.
  proof,

  /// The code is wrong, spent or out of time.
  codeRejected,

  /// garam takes something of the address or the password in no account.
  notTaken,

  /// garam mails no codes here.
  mailOff,

  /// garam mails nothing to the address.
  mailSuppressed,

  tooMany,

  /// garam was not reached, or did not say: the list tells what stands.
  unreachable,
}

class MethodRefused implements Exception {
  const MethodRefused(this.why);
  final MethodRefusal why;

  @override
  String toString() => 'way refused: ${why.name}';
}

/// A way to sign in added to the account or taken off it.
class SignInChange {
  const SignInChange({
    required this.id,
    required this.kind,
    required this.added,
    required this.at,
  });

  /// What it is closed by.
  final String id;

  /// The name garam knows the way by.
  final String kind;
  final bool added;
  final DateTime at;
}

/// What a provider answered about the person, for a way not added yet.
/// What proves it is held here alone and goes with this object.
abstract interface class ProvenWay {
  SignInWith get way;

  /// What the provider calls the person, where it said.
  String? get name;

  /// Adds the way to the account. Throws [MethodRefused].
  Future<void> add();
}

/// A code mailed to an address that is to be added.
abstract interface class MailedWay {
  /// Spends [code] and adds the address. An account that has no password
  /// is given [password]; one that has keeps its own. Throws
  /// [MethodRefused].
  Future<void> add(String code, {String? password});
}

/// The ways to sign in of the person signed in. Signing in again, which a
/// change may take, is [DeletionPort]'s.
abstract interface class WaysPort implements DeletionPort, SessionsPort {
  /// Throws [MethodRefused].
  Future<SignInMethods> signInMethods();

  /// Asks [way] who the person is, for this phone's key. Null where they
  /// gave up. Throws [MethodRefused].
  Future<ProvenWay?> proveProvider(SignInWith way);

  /// Mails a code to [email]. Throws [MethodRefused].
  Future<MailedWay> mailWayCode(String email);

  /// Takes the way of [kind] off, which signs out whoever signed in by it.
  /// A way already gone is no refusal. Throws [MethodRefused].
  Future<void> removeSignInMethod(String kind);

  /// The changes of the ways garam still tells of that were not closed on
  /// this phone, the newest first (garam ADR-0462 decision 16). Throws
  /// [MethodRefused].
  Future<List<SignInChange>> signInChanges();

  /// Keeps [change] from being told again on this phone.
  Future<void> closeSignInChange(SignInChange change);

  /// Opens the person's profile on the web, where a password is
  /// changed.
  Future<void> openProfile();
}
