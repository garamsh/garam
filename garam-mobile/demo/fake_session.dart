import 'package:flutter/foundation.dart';
import 'package:garam_mobile/auth/session_port.dart';

import 'fake_host.dart';

/// A session made up: it refuses what it was told to.
class FakeSession with ChangeNotifier implements SessionPort {
  FakeSession({
    this.signedIn = true,
    this.refusal,
    this.ways = const {SignInWith.google},
    this.unreached = false,
    this.unmade,
  });

  @override
  bool? signedIn;

  SignInRefusal? refusal;

  Set<SignInWith> ways;

  /// Whether garam is not reached for [offers].
  bool unreached;

  /// What [signInWith] finds where no account is there yet: the name the
  /// provider gave.
  String? unmade;

  /// What was asked, so a test reads it; each says [demoMarker].
  final asked = <String>[];

  @override
  Future<void> signIn(String username, String password) async {
    asked.add('$demoMarker sign in $username');
    _open();
  }

  @override
  Future<Set<SignInWith>> offers() async {
    if (unreached) throw const SignInRefused(SignInRefusal.unreachable);
    return ways;
  }

  @override
  Future<NewAccount?> signInWith(SignInWith way) async {
    asked.add('$demoMarker sign in with ${way.name}');
    if (unmade case final name?) return _DemoAccount(this, name);
    _open();
    return null;
  }

  @override
  Future<void> read(LegalPage page, {required bool korean}) async {
    asked.add('$demoMarker read ${page.name}');
  }

  @override
  Future<void> signOut() async {
    signedIn = false;
    notifyListeners();
  }

  void _open() {
    if (refusal case final why?) throw SignInRefused(why);
    signedIn = true;
    notifyListeners();
  }
}

class _DemoAccount implements NewAccount {
  const _DemoAccount(this._session, this.name);

  final FakeSession _session;

  @override
  final String name;

  @override
  Future<void> create() async {
    _session.asked.add('$demoMarker create account');
    _session._open();
  }
}
