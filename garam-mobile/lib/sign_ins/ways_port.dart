import '../deletion/deletion_port.dart';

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

/// The ways to sign in of the person signed in. Signing in again, which a
/// change may take, is [DeletionPort]'s.
abstract interface class WaysPort implements DeletionPort {
  /// Throws [MethodRefused].
  Future<SignInMethods> signInMethods();

  /// Takes the way of [kind] off, which signs out whoever signed in by it.
  /// A way already gone is no refusal. Throws [MethodRefused].
  Future<void> removeSignInMethod(String kind);

  /// Opens the person's profile on the web, where the devices signed in
  /// are listed and each can be signed out.
  Future<void> openProfile();
}
