import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/account.dart';
import 'package:garam_mobile/auth/token_vault.dart';

import 'fake_issuer.dart';

void main() {
  late FakeIssuer issuer;
  late MemoryVault vault;
  late FakeKey key;
  late DateTime now;

  Account account() =>
      Account(endpoint: issuer.origin, vault: vault, key: key, now: () => now);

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
        () => Account(endpoint: endpoint, vault: vault, key: key),
        throwsArgumentError,
        reason: endpoint,
      );
    }
  });
}
