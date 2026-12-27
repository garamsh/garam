import 'session_port.dart';

/// What a provider says of the person who signed in to it.
class IdCredential {
  const IdCredential(this.idToken, {this.name});

  final String idToken;
  final String? name;
}

/// The sign-ins the phone itself shows.
abstract interface class IdentityProviders {
  bool supports(SignInWith way);

  /// Asks the person to sign in to [way] for an ID token that carries
  /// [nonce]. Answers null where they gave up.
  Future<IdCredential?> ask(SignInWith way, {required String nonce});
}
