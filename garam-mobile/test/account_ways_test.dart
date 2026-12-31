import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences_platform_interface/in_memory_shared_preferences_async.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';
import 'package:garam_mobile/auth/account.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/token_vault.dart';
import 'package:garam_mobile/sign_ins/closed_changes.dart';
import 'package:garam_mobile/sign_ins/sessions_port.dart';
import 'package:garam_mobile/sign_ins/ways_port.dart';

import 'fake_issuer.dart';

Matcher refused(MethodRefusal why) =>
    throwsA(isA<MethodRefused>().having((e) => e.why, 'why', why));

void main() {
  late FakeIssuer issuer;
  final now = DateTime.utc(2027);

  setUp(() async {
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
    issuer = await FakeIssuer.start();
  });
  tearDown(() => issuer.stop());

  Future<Account> signedIn() async {
    final phone = Account(
      endpoint: issuer.origin,
      vault: MemoryVault()
        ..kept = Tokens(
          access: 'access-0',
          accessEnds: now.add(const Duration(hours: 1)),
          refresh: 'refresh-0',
        ),
      key: FakeKey(),
      identity: FakeIdentity(),
      now: () => now,
      patience: const Duration(milliseconds: 300),
    );
    await phone.open(firstRun: false);
    return phone;
  }

  test('the signed-in devices are read from a list', () async {
    issuer.sessions = (
      HttpStatus.ok,
      [
        {
          'id': 'a',
          'kind': 'app',
          'name': '맥 앱',
          'createdAt': '2026-12-01T00:00:00Z',
          'lastUsedAt': '2026-12-02T00:00:00Z',
          'current': true,
        },
        {
          'id': 'b',
          'kind': 'browser',
          'createdAt': '2026-12-03T00:00:00Z',
          'current': false,
        },
      ],
    );

    final read = await (await signedIn()).signedInDevices();

    expect(
      [for (final it in read) (it.id, it.browser, it.name, it.current)],
      [('a', false, '맥 앱', true), ('b', true, '', false)],
    );
    expect(read.first.usedAt, DateTime.utc(2026, 12, 2));
    expect(read.last.usedAt, isNull);
  });

  test('devices garam does not say are not read as none', () async {
    final phone = await signedIn();
    for (final answer in <(int, Object)>[
      (HttpStatus.internalServerError, const <Object>[]),
      (HttpStatus.ok, const <String, Object>{}),
      (
        HttpStatus.ok,
        [
          {'id': 'a'},
        ],
      ),
    ]) {
      issuer.sessions = answer;

      await expectLater(
        phone.signedInDevices(),
        throwsA(isA<SessionsFailed>()),
      );
    }
  });

  test('a device is signed out by its id, one already out too', () async {
    final phone = await signedIn();

    await phone.signOutDevice('b');
    final asked = issuer.received.last;
    expect((asked.method, asked.path), ('DELETE', '/api/v1/me/sessions/b'));

    issuer.sessionEnd = HttpStatus.notFound;
    await phone.signOutDevice('b');

    issuer.sessionEnd = HttpStatus.internalServerError;
    await expectLater(phone.signOutDevice('b'), throwsA(isA<SessionsFailed>()));
  });

  test('the ways are read with whose they are', () async {
    final read = await (await signedIn()).signInMethods();

    expect(read.nickname, '샘');
    expect(
      [for (final way in read.ways) (way.kind, way.current)],
      [('google', true), ('email', false)],
    );
  });

  test('ways garam does not say are not read as none', () async {
    issuer.ways = (HttpStatus.internalServerError, <String, Object>{});

    await expectLater(
      (await signedIn()).signInMethods(),
      refused(MethodRefusal.unreachable),
    );
  });

  Map<String, Object?> change(String id, String kind, String what, int day) => {
    'id': id,
    'kind': kind,
    'change': what,
    'at': '2026-12-${day}T03:00:00Z',
  };

  test('changes are told newest first until closed on the phone', () async {
    issuer.signInChanges = [
      change('one', 'apple', 'added', 10),
      change('two', 'email', 'removed', 20),
    ];
    final phone = await signedIn();

    final told = await phone.signInChanges();
    expect(
      [for (final it in told) (it.id, it.kind, it.added)],
      [('two', 'email', false), ('one', 'apple', true)],
    );

    await phone.closeSignInChange(told.first);
    expect([for (final it in await phone.signInChanges()) it.id], ['one']);
  });

  test('the latest closed changes are kept and no more', () async {
    final phone = await signedIn();
    for (var i = 0; i < 60; i++) {
      await phone.closeSignInChange(
        SignInChange(id: '$i', kind: 'email', added: true, at: now),
      );
    }

    final kept = await const ClosedChanges().read();
    expect((kept.length, kept.first, kept.last), (50, '10', '59'));
  });

  test('no change is told where garam names none', () async {
    expect(await (await signedIn()).signInChanges(), isEmpty);
  });

  test('the way taken off is the one named', () async {
    await (await signedIn()).removeSignInMethod('email');

    final asked = issuer.received.last;
    expect((asked.method, asked.path), ('DELETE', '/api/v1/me/sign-ins/email'));
  });

  test('a way already gone is no refusal', () async {
    issuer.removal = (HttpStatus.notFound, null);

    await (await signedIn()).removeSignInMethod('email');
  });

  for (final (status, reason, why) in const [
    (403, 'sign_in_again', MethodRefusal.signInAgain),
    (403, 'sign_in_other_way', MethodRefusal.otherWay),
    (403, 'way_added_recently', MethodRefusal.addedRecently),
    (403, 'another', MethodRefusal.unreachable),
    (409, 'last_way', MethodRefusal.last),
    (429, null, MethodRefusal.tooMany),
    (500, null, MethodRefusal.unreachable),
  ]) {
    test('$status $reason keeps the way as ${why.name}', () async {
      issuer.removal = (status, reason);

      await expectLater(
        (await signedIn()).removeSignInMethod('email'),
        refused(why),
      );
    });
  }

  test('a way a provider proved is added with its token', () async {
    final proven = await (await signedIn()).proveProvider(SignInWith.apple);
    await proven!.add();

    final asked = issuer.received.last;
    expect((asked.method, asked.path), ('POST', '/api/v1/me/sign-ins'));
    expect(asked.json, {
      'apple': {'idToken': 'id-token'},
    });
  });

  test('an address is added with the flow its code was mailed for', () async {
    final mailed = await (await signedIn()).mailWayCode('sam@example.com');
    await mailed.add('12345678', password: 'long enough for it');

    expect(issuer.received.last.json, {
      'email': {
        'email': 'sam@example.com',
        'flow': 'flow-1',
        'code': '12345678',
        'password': 'long enough for it',
      },
    });
  });

  for (final (status, reason, why) in const [
    (400, null, MethodRefusal.notTaken),
    (401, 'code_rejected', MethodRefusal.codeRejected),
    (401, 'id_token_rejected', MethodRefusal.proof),
    (403, 'sign_in_again', MethodRefusal.signInAgain),
    (409, 'way_elsewhere', MethodRefusal.elsewhere),
    (409, 'way_exists', MethodRefusal.exists),
    (429, null, MethodRefusal.tooMany),
    (500, null, MethodRefusal.unreachable),
  ]) {
    test('adding answered $status $reason is ${why.name}', () async {
      issuer.addition = (status, reason);
      final proven = await (await signedIn()).proveProvider(SignInWith.google);

      await expectLater(proven!.add(), refused(why));
    });
  }

  for (final (reason, sent) in const [
    ('code_rejected', 1),
    ('id_token_rejected', 1),
    // The session's token ran out: it is renewed and sent once more.
    (null, 2),
  ]) {
    test('a 401 of reason $reason is sent $sent times', () async {
      issuer.addition = (HttpStatus.unauthorized, reason);
      final proven = await (await signedIn()).proveProvider(SignInWith.google);

      await expectLater(proven!.add(), throwsA(isA<MethodRefused>()));

      expect(
        issuer.received.where(
          (got) => got.path == '/api/v1/me/sign-ins' && got.method == 'POST',
        ),
        hasLength(sent),
      );
    });
  }

  for (final (status, reason, why) in const [
    (400, '', MethodRefusal.notAddress),
    (409, 'mail_suppressed', MethodRefusal.mailSuppressed),
    (429, '', MethodRefusal.tooMany),
    (500, '', MethodRefusal.unreachable),
  ]) {
    test('mailing a code answered $status $reason is ${why.name}', () async {
      issuer.codeRefused = (status, reason);

      await expectLater(
        (await signedIn()).mailWayCode('sam@example.com'),
        refused(why),
      );
    });
  }
}
