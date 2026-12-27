import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:google_sign_in_platform_interface/google_sign_in_platform_interface.dart';

import 'identity_port.dart';
import 'session_port.dart';

/// The deployment's web client with Google, which Android's Credential
/// Manager issues an ID token for. Public: the web sign-in sends it too.
/// The iPhone's own client is in ios/Flutter/Google.xcconfig.
const googleWebClientId = String.fromEnvironment(
  'GARAM_GOOGLE_WEB_CLIENT_ID',
  defaultValue: '816987853465-kmh9j9nfitg6ju8br2q9lhcoujin12k2.apps.googleusercontent.com',
);

/// Google's Credential Manager on Android, Google's SDK and Sign in with
/// Apple on iPhone (AppleSignIn.swift). Neither keeps a session: what
/// garam gives is the only one.
class PlatformIdentity implements IdentityProviders {
  static const apple = MethodChannel('sh.garam.mobile/apple');

  bool get _iPhone => defaultTargetPlatform == TargetPlatform.iOS;

  @override
  bool supports(SignInWith way) => switch (way) {
    SignInWith.google => _iPhone || googleWebClientId.isNotEmpty,
    SignInWith.apple => _iPhone,
  };

  @override
  Future<IdCredential?> ask(SignInWith way, {required String nonce}) =>
      switch (way) {
        SignInWith.google => _google(nonce),
        SignInWith.apple => _apple(nonce),
      };

  // The platform is reached without the package's own front, which takes
  // a nonce once for the life of the app; the nonce here changes with the
  // phone's key.
  Future<IdCredential?> _google(String nonce) async {
    final google = GoogleSignInPlatform.instance;
    await google.init(
      InitParameters(
        serverClientId: _iPhone ? null : googleWebClientId,
        nonce: nonce,
      ),
    );
    try {
      final result = await google.authenticate(const AuthenticateParameters());
      final token = result.authenticationTokens.idToken;
      if (token == null) throw const FormatException('no ID token');
      return IdCredential(token, name: result.user.displayName);
    } on GoogleSignInException catch (error) {
      if (error.code == GoogleSignInExceptionCode.canceled) return null;
      rethrow;
    } finally {
      await google.signOut(const SignOutParams());
    }
  }

  Future<IdCredential?> _apple(String nonce) async {
    final given = await apple.invokeMapMethod<String, String>('signIn', nonce);
    if (given == null) return null;
    final token = given['idToken'];
    if (token == null) throw const FormatException('no ID token');
    return IdCredential(token, name: given['name']);
  }
}
