import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/account.dart';
import 'package:garam_mobile/auth/dpop.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/token_vault.dart';

import 'fake_issuer.dart';

void main() {
  late FakeIssuer issuer;
  late MemoryVault vault;
  late FakeKey key;
  late DateTime now;
  late FakeIdentity identity;

  Account account() => Account(
    endpoint: issuer.origin,
    vault: vault,
    key: key,
    identity: identity,
    now: () => now,
  );

  /// A phone already signed in, its access token good for an hour.
  Future<Account> signedIn() async {
    vault.kept = Tokens(
      access: 'access-0',
      accessEnds: now.add(const Duration(hours: 1)),
      refresh: 'refresh-0',
    );
    final phone = account();
    await phone.open(firstRun: false);
    return phone;
  }

  setUp(() async {
    issuer = await FakeIssuer.start();
    vault = MemoryVault();
    key = FakeKey();
    identity = FakeIdentity();
    now = DateTime.utc(2027);
  });
  tearDown(() => issuer.stop());

  test('a token good for a while is used as it is', () async {
    final phone = await signedIn();

    expect(await phone.accessToken(), 'access-0');
    expect(issuer.received, isEmpty);
  });

  test('a lapsing token is refreshed once for all who ask', () async {
    final phone = await signedIn();
    now = now.add(const Duration(minutes: 59, seconds: 30));

    final tokens = await Future.wait([
      phone.accessToken(),
      phone.accessToken(),
    ]);

    expect(tokens, ['access-1', 'access-1']);
    // Refused for lacking a nonce, then sent again naming it.
    expect(issuer.received, hasLength(2));
    final sent = issuer.received.last;
    expect(sent.form['client_id'], 'mobile');
    expect(sent.form['refresh_token'], 'refresh-0');
    expect(sent.proof['nonce'], 'first');
    expect(sent.proof['htu'], '${issuer.origin}/api/oauth/token');
    expect(sent.proof['jti'], isNot(issuer.received.first.proof['jti']));
    expect(vault.kept!.refresh, 'refresh-1');
  });

  test('a session garam ended is forgotten with its key', () async {
    final phone = await signedIn();
    now = now.add(const Duration(hours: 2));
    issuer.refusal = 'invalid_grant';

    expect(await phone.accessToken(), isNull);
    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
  });

  test('signing out ends the session at garam and on the phone', () async {
    final phone = await signedIn();

    await phone.signOut();

    expect(issuer.received.last.path, '/api/v1/auth/logout');
    expect(
      issuer.received.last.headers.value('authorization'),
      'Bearer access-0',
    );
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
  });

  test('signing out forgets the session where garam is not reached', () async {
    final phone = await signedIn();
    await issuer.stop();

    await phone.signOut();

    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
  });

  test('a new install deletes what an earlier one left', () async {
    await signedIn();
    final reinstalled = account();

    await reinstalled.open(firstRun: true);

    expect(reinstalled.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
  });

  test('a later run keeps the session', () async {
    await signedIn();
    final again = account();

    await again.open(firstRun: false);

    expect(again.signedIn, isTrue);
  });

  test('a build names https, or this machine alone', () {
    for (final endpoint in [
      'http://garam.sh',
      'https://garam.sh/api',
      'https://someone@garam.sh',
      'garam.sh',
    ]) {
      expect(
        () => Account(
          endpoint: endpoint,
          vault: vault,
          key: key,
          identity: identity,
        ),
        throwsArgumentError,
        reason: endpoint,
      );
    }
  });

  test('a password opens a session bound to the phone', () async {
    final phone = account();
    await phone.open(firstRun: false);
    expect(phone.signedIn, isFalse);

    await phone.signIn('sam', 'a long password');

    expect(phone.signedIn, isTrue);
    expect(vault.kept!.access, 'access-app');
    expect(vault.known, 'known-1');
    final sent = issuer.received.last;
    expect(sent.json, {
      'client': 'mobile',
      'deviceName': 'iPhone',
      'password': {'username': 'sam', 'password': 'a long password'},
    });
    expect(sent.proof['htu'], '${issuer.origin}/api/v1/auth/app/session');
    expect(sent.proof['nonce'], 'first');
    expect(issuer.received, hasLength(2));
  });

  test('the next sign-in says the phone is known', () async {
    final phone = account();
    await phone.open(firstRun: false);
    await phone.signIn('sam', 'a long password');
    await phone.signOut();

    await phone.signIn('sam', 'a long password');

    expect(issuer.received.last.json['known'], 'known-1');
  });

  for (final (status, reason, why) in [
    (401, null, SignInRefusal.wrong),
    (429, null, SignInRefusal.tooMany),
    (409, 'account_erasing', SignInRefusal.erasing),
    (403, null, SignInRefusal.unreachable),
  ]) {
    test('a $status refuses as ${why.name} and keeps nothing', () async {
      issuer.refused = (status, reason);
      final phone = account();
      await phone.open(firstRun: false);

      await expectLater(
        phone.signIn('sam', 'a long password'),
        throwsA(isA<SignInRefused>().having((e) => e.why, 'why', why)),
      );
      expect(phone.signedIn, isFalse);
      expect(vault.kept, isNull);
    });
  }

  test('the ways offered are what garam and the phone both have', () async {
    final phone = account();

    expect(await phone.offers(), {SignInWith.google, SignInWith.apple});

    identity.supported = {SignInWith.google};
    expect(await phone.offers(), {SignInWith.google});

    issuer.providers = <String>[];
    expect(await phone.offers(), isEmpty);
  });

  test('a list of ways that is none is garam not reached', () async {
    issuer.providers = {'status': 503};

    await expectLater(
      account().offers(),
      throwsA(
        isA<SignInRefused>().having(
          (e) => e.why,
          'why',
          SignInRefusal.unreachable,
        ),
      ),
    );
  });

  test("a provider's token opens a session, asked for this key", () async {
    final phone = account();
    await phone.open(firstRun: false);

    expect(await phone.signInWith(SignInWith.google), isNull);

    expect(phone.signedIn, isTrue);
    expect(issuer.received.last.json['google'], {'idToken': 'id-token'});
    expect(identity.nonces, [appNonce('google', await key.publicPoint())]);
  });

  test("Apple's name goes beside its token", () async {
    final phone = account();
    await phone.open(firstRun: false);

    await phone.signInWith(SignInWith.apple);

    expect(issuer.received.last.json['apple'], {
      'idToken': 'id-token',
      'nickname': '샘',
    });
  });

  test('giving up at the provider asks garam for nothing', () async {
    identity.given = null;
    final phone = account();

    expect(await phone.signInWith(SignInWith.google), isNull);
    expect(issuer.received, isEmpty);
  });

  test('a new account is made once the age is confirmed', () async {
    issuer.unmade = true;
    final phone = account();
    await phone.open(firstRun: false);

    final unmade = await phone.signInWith(SignInWith.google);

    expect(unmade!.name, '샘');
    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNull);

    await unmade.create();

    expect(phone.signedIn, isTrue);
    expect(issuer.received.last.json['google'], {
      'idToken': 'id-token',
      'ageConfirmed': true,
    });
    expect(identity.nonces, hasLength(1));
  });

  for (final (name, act) in <(String, void Function())>[
    ('garam refuses', () => issuer.refused = (401, 'id_token_rejected')),
    ('the provider fails', () => identity.fails = true),
  ]) {
    test('a sign-in $name did not finish', () async {
      act();
      final phone = account();
      await phone.open(firstRun: false);

      await expectLater(
        phone.signInWith(SignInWith.google),
        throwsA(
          isA<SignInRefused>().having(
            (e) => e.why,
            'why',
            SignInRefusal.expired,
          ),
        ),
      );
      expect(phone.signedIn, isFalse);
    });
  }
}
