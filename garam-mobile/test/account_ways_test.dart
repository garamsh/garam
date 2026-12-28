import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/account.dart';
import 'package:garam_mobile/auth/token_vault.dart';
import 'package:garam_mobile/sign_ins/ways_port.dart';

import 'fake_issuer.dart';

Matcher refused(MethodRefusal why) =>
    throwsA(isA<MethodRefused>().having((e) => e.why, 'why', why));

void main() {
  late FakeIssuer issuer;
  final now = DateTime.utc(2027);

  setUp(() async => issuer = await FakeIssuer.start());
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
}
