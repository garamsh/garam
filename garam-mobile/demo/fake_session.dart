import 'package:flutter/foundation.dart';
import 'package:garam_mobile/auth/session_port.dart';

import 'fake_host.dart';

/// A session made up: it refuses what it was told to.
class FakeSession with ChangeNotifier implements SessionPort {
  FakeSession({this.signedIn = true, this.refusal});

  @override
  bool? signedIn;

  SignInRefusal? refusal;

  /// What was asked, so a test reads it; each says [demoMarker].
  final asked = <String>[];

  @override
  Future<void> signIn(String username, String password) async {
    asked.add('$demoMarker sign in $username');
    if (refusal case final why?) throw SignInRefused(why);
    signedIn = true;
    notifyListeners();
  }

  @override
  Future<void> signOut() async {
    signedIn = false;
    notifyListeners();
  }
}
