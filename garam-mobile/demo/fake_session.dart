import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/deletion/deletion_port.dart';
import 'package:garam_mobile/sign_ins/sessions_port.dart';
import 'package:garam_mobile/sign_ins/ways_port.dart';

import 'fake_host.dart';

/// A session made up: it refuses what it was told to.
class FakeSession with ChangeNotifier implements WaysPort {
  @override
  bool get leaving => false;

  FakeSession({
    this.signedIn = true,
    this.refusal,
    this.ways = const {SignInWith.google},
    this.email = false,
    this.unreached = false,
    this.unmade,
    this.account = const AccountDeletion(nickname: '샘'),
  });

  @override
  bool? signedIn;

  SignInRefusal? refusal;

  Set<SignInWith> ways;

  /// Whether an account is made with an address.
  bool email;

  /// What a mailed code is refused with, until a test changes it.
  SignInRefusal? codeRefusal;

  /// The providers that refusal names.
  Set<SignInWith> accounts = const {};

  /// Whether garam is not reached for [offers].
  bool unreached;

  /// What [signInWith] finds where no account is there yet: the name the
  /// provider gave.
  String? unmade;

  /// How the account stands.
  AccountDeletion account;

  /// Set, neither [deletion] nor what sends a request is answered until
  /// it is completed.
  Completer<void>? held;

  /// Set, [deletion] is refused with it.
  DeletionRefusal? unread;

  /// What asking for the deletion, or taking it back, is refused with.
  DeletionRefused? deletionRefusal;

  /// Whether the person is in an organization.
  bool member = false;

  /// Whether the last sign-in with a provider came with the age.
  bool? aged;

  /// How many codes were mailed, and which of them was last spent.
  var mailed = 0;
  int? spent;

  /// The password the last mailed code was used with.
  String? used;

  /// The devices the account is signed in on.
  var devicesSignedIn = [
    SignedInDevice(id: 'here', createdAt: DateTime(2026, 12, 1), current: true),
    SignedInDevice(
      id: 'linux',
      name: '리눅스 앱',
      createdAt: DateTime(2026, 11, 2),
      usedAt: DateTime(2026, 12, 28, 9),
    ),
    SignedInDevice(
      id: 'chrome',
      name: '윈도우의 크롬',
      createdAt: DateTime(2026, 11, 3),
      usedAt: DateTime(2026, 12, 27, 9),
    ),
    SignedInDevice(
      id: 'mac',
      name: '맥 앱',
      createdAt: DateTime(2026, 11, 4),
      usedAt: DateTime(2026, 12, 26, 9),
    ),
    SignedInDevice(id: 'web', browser: true, createdAt: DateTime(2026, 12, 3)),
  ];

  /// Set, the devices are not read, or the one named is not signed out.
  bool devicesUnread = false;
  var devicesKept = <String>{};

  @override
  Future<List<SignedInDevice>> signedInDevices() async {
    if (devicesUnread) throw const SessionsFailed();
    return devicesSignedIn;
  }

  @override
  Future<void> signOutDevice(String id) async {
    if (devicesKept.contains(id)) throw const SessionsFailed();
    devicesSignedIn = [
      for (final device in devicesSignedIn)
        if (device.id != id) device,
    ];
  }

  /// The account's ways to sign in.
  var methods = const [
    SignInMethod('google', current: true),
    SignInMethod('email'),
  ];

  /// The changes of the ways that are told of.
  var changes = <SignInChange>[];

  @override
  Future<List<SignInChange>> signInChanges() async => [...changes];

  @override
  Future<void> closeSignInChange(SignInChange change) async =>
      changes.removeWhere((one) => one.id == change.id);

  /// What taking a way off is refused with, one for each time asked.
  final removalRefusals = <MethodRefusal>[];

  /// What adding a way is refused with, the first first.
  final addRefusals = <MethodRefusal>[];

  /// Set, the next way added is taken and its answer lost.
  bool addLost = false;

  /// How many codes to add an address were mailed, and which was spent.
  var waysMailed = 0;
  int? waySpent;

  /// What a provider calls the person who proves a way, and whether
  /// they give up there.
  String? provenName = '샘';
  bool gaveUp = false;

  /// Whether the ways cannot be read.
  bool methodsUnread = false;

  /// What was asked, so a test reads it; each says [demoMarker].
  final asked = <String>[];

  @override
  Future<void> signIn(String username, String password) async {
    asked.add('$demoMarker sign in $username');
    _open();
  }

  @override
  Future<Offers> offers() async {
    if (unreached) throw const SignInRefused(SignInRefusal.unreachable);
    return Offers(ways: ways, email: email);
  }

  @override
  Future<void> register(String username, String password) async {
    asked.add('$demoMarker register $username');
    _open();
  }

  @override
  Future<MailedCode> mailCode(String email) async {
    asked.add('$demoMarker mail a code to $email');
    await held?.future;
    if (refusal case final why?) throw SignInRefused(why);
    return _DemoCode(this, ++mailed);
  }

  @override
  Future<NewAccount?> signInWith(SignInWith way, {bool aged = false}) async {
    asked.add('$demoMarker sign in with ${way.name}');
    this.aged = aged;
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

  @override
  bool deletionUnsure = false;

  @override
  Future<AccountDeletion> deletion() async {
    await held?.future;
    if (unread case final why?) throw DeletionRefused(why);
    return account;
  }

  @override
  Future<bool> inOrganization() async => member;

  @override
  Future<SignInMethods> signInMethods() async {
    if (methodsUnread) {
      throw const MethodRefused(MethodRefusal.unreachable);
    }
    return SignInMethods(nickname: account.nickname, ways: methods);
  }

  var profileOpened = 0;

  @override
  Future<void> openProfile() async => profileOpened++;

  @override
  Future<ProvenWay?> proveProvider(SignInWith way) async {
    asked.add('$demoMarker prove ${way.name}');
    if (gaveUp) return null;
    return _DemoProven(this, way, provenName);
  }

  @override
  Future<MailedWay> mailWayCode(String email) async {
    asked.add('$demoMarker mail a code to add $email');
    return _DemoMailedWay(this, ++waysMailed);
  }

  void _add(String kind, String how) {
    asked.add('$demoMarker add $how');
    if (addRefusals.isNotEmpty) {
      throw MethodRefused(addRefusals.removeAt(0));
    }
    methods = [...methods, SignInMethod(kind)];
    if (addLost) {
      addLost = false;
      throw const MethodRefused(MethodRefusal.unreachable);
    }
  }

  @override
  Future<void> removeSignInMethod(String kind) async {
    asked.add('$demoMarker take off $kind');
    if (removalRefusals.isNotEmpty) {
      throw MethodRefused(removalRefusals.removeAt(0));
    }
    methods = [
      for (final way in methods)
        if (way.kind != kind) way,
    ];
  }

  @override
  Future<void> signInAgain(String username, String password) async {
    asked.add('$demoMarker sign in again $username');
    _open();
  }

  @override
  Future<bool> signInAgainWith(SignInWith way) async {
    asked.add('$demoMarker sign in again with ${way.name}');
    _open();
    return true;
  }

  @override
  Future<void> requestDeletion() async {
    asked.add('$demoMarker ask for deletion');
    await held?.future;
    if (deletionRefusal case final refusal?) throw refusal;
    await signOut();
  }

  @override
  Future<void> keepAccount() async {
    asked.add('$demoMarker keep account');
    if (deletionRefusal case final refusal?) throw refusal;
    account = AccountDeletion(nickname: account.nickname, offered: true);
    notifyListeners();
  }

  @override
  Future<void> openOrganization(String slug, OrganizationPage page) async {
    asked.add('$demoMarker open $slug ${page.name}');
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

class _DemoCode implements MailedCode {
  const _DemoCode(this._session, this._mail);

  final FakeSession _session;
  final int _mail;

  @override
  Future<void> use(
    String code, {
    required String password,
    String? name,
    bool separate = false,
  }) async {
    _session.used = password;
    _session.spent = _mail;
    await _session.held?.future;
    final doing = name == null ? 'replacing' : 'naming';
    _session.asked.add(
      '$demoMarker use code $code $doing${separate ? ' separately' : ''}',
    );
    // Another account is made for who asked for one.
    final made =
        _session.codeRefusal == SignInRefusal.accountAbsent && name != null;
    if (_session.codeRefusal case final why? when !separate && !made) {
      throw SignInRefused(why, accounts: _session.accounts);
    }
    _session._open();
  }
}

class _DemoProven implements ProvenWay {
  _DemoProven(this._session, this.way, this.name);

  final FakeSession _session;

  @override
  final SignInWith way;

  @override
  final String? name;

  @override
  Future<void> add() async => _session._add(way.name, way.name);
}

class _DemoMailedWay implements MailedWay {
  _DemoMailedWay(this._session, this._number);

  final FakeSession _session;
  final int _number;

  @override
  Future<void> add(String code, {String? password}) async {
    _session.waySpent = _number;
    _session._add(
      'email',
      'email $code${password == null ? '' : ' with a password'}',
    );
  }
}
