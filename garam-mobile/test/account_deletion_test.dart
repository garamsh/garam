import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/auth/account.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/token_vault.dart';
import 'package:garam_mobile/deletion/deletion_port.dart';

import 'fake_issuer.dart';

Matcher refused(DeletionRefusal why) =>
    throwsA(isA<DeletionRefused>().having((e) => e.why, 'why', why));

Matcher unsigned(SignInRefusal why) =>
    throwsA(isA<SignInRefused>().having((e) => e.why, 'why', why));

void main() {
  late FakeIssuer issuer;
  late MemoryVault vault;
  late FakeKey key;
  late FakeIdentity identity;
  final now = DateTime.utc(2027);

  setUp(() async {
    issuer = await FakeIssuer.start();
    vault = MemoryVault();
    key = FakeKey();
    identity = FakeIdentity();
  });
  tearDown(() => issuer.stop());

  Future<Account> signedIn() async {
    vault.kept = Tokens(
      access: 'access-0',
      accessEnds: now.add(const Duration(hours: 1)),
      refresh: 'refresh-0',
    );
    final phone = Account(
      endpoint: issuer.origin,
      vault: vault,
      key: key,
      identity: identity,
      now: () => now,
      patience: const Duration(milliseconds: 300),
    );
    await phone.open(firstRun: false);
    return phone;
  }

  /// The bearers that were signed out.
  Iterable<String?> ended() => [
    for (final got in issuer.received)
      if (got.path == '/api/v1/auth/logout') got.headers.value('authorization'),
  ];

  test('a server that does not say takes no request', () async {
    issuer.deletion['GET'] = (
      HttpStatus.ok,
      {'nickname': '샘', 'handOver': <Object>[], 'connections': 0},
    );
    final phone = await signedIn();

    expect((await phone.deletion()).offered, isFalse);
  });

  test('the phone forgets once garam says the deletion stands', () async {
    issuer.deletion['PUT'] = (HttpStatus.ok, {'dueAt': '2027-01-08T00:00:00Z'});
    final phone = await signedIn();

    await phone.requestDeletion();

    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
  });

  for (final (what, answer) in <(String, (int, Object?)?)>[
    ('a lost answer', null),
    ('an ended session', (HttpStatus.unauthorized, null)),
    ('a failing server', (HttpStatus.internalServerError, null)),
    ('a yes with no date', (HttpStatus.ok, <String, Object>{})),
  ]) {
    test('$what says neither way and keeps everything', () async {
      if (answer == null) {
        issuer.deletionDropped = true;
      } else {
        issuer.deletion['PUT'] = answer;
      }
      final phone = await signedIn();

      await expectLater(
        phone.requestDeletion(),
        refused(DeletionRefusal.unanswered),
      );
      expect(phone.signedIn, isTrue);
      expect(vault.kept, isNotNull);
      expect(key.deleted, isFalse);
    });
  }

  test('garam says why it will not', () async {
    final phone = await signedIn();

    issuer.deletion['PUT'] = (
      HttpStatus.forbidden,
      {'reason': 'sign_in_again'},
    );
    await expectLater(
      phone.requestDeletion(),
      refused(DeletionRefusal.signInAgain),
    );

    issuer.deletion['PUT'] = (
      HttpStatus.conflict,
      {
        'reason': 'last_owner',
        'organizations': [
          {'slug': 'miru', 'name': '미루'},
        ],
      },
    );
    await expectLater(
      phone.requestDeletion(),
      throwsA(
        isA<DeletionRefused>().having((e) => e.organizations, 'organizations', [
          (slug: 'miru', name: '미루'),
        ]),
      ),
    );
    expect(phone.signedIn, isTrue);
  });

  test('the same person signing in again takes the new session', () async {
    final phone = await signedIn();
    await phone.deletion();

    await phone.signInAgain('sam', 'a password');
    await pumpEventQueue();

    expect(vault.kept!.access, 'access-app');
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(ended(), ['Bearer access-0']);
  });

  test('somebody else signing in is ended and not kept', () async {
    issuer.people['Bearer access-app'] = 'grn:person:kim';
    final phone = await signedIn();
    await phone.deletion();

    await expectLater(
      phone.signInAgain('kim', 'a password'),
      unsigned(SignInRefusal.otherAccount),
    );

    expect(vault.kept!.access, 'access-0');
    expect(ended(), ['Bearer access-app']);
  });

  test('an account found being deleted is signed in to', () async {
    final phone = await signedIn();
    await phone.deletion();
    // The request stood and its answer was lost: garam says no more of
    // who this is.
    issuer.people.remove('Bearer access-app');

    await phone.signInAgain('sam', 'a password');

    expect(vault.kept!.access, 'access-app');
  });

  test('a provider account that is new is made by no sign-in again', () async {
    issuer.unmade = true;
    final phone = await signedIn();
    await phone.deletion();

    await expectLater(
      phone.signInAgainWith(SignInWith.google),
      unsigned(SignInRefusal.otherAccount),
    );

    expect(
      issuer.received.where((got) => got.body.contains('ageConfirmed')),
      isEmpty,
    );
    expect(vault.kept!.access, 'access-0');
  });

  test('nobody is taken where who this is was never read', () async {
    issuer.people.clear();
    final phone = await signedIn();
    // Unread: /v1/me answered as for an account being deleted.
    await expectLater(
      phone.signInAgain('sam', 'a password'),
      unsigned(SignInRefusal.unreachable),
    );
    expect(vault.kept!.access, 'access-0');
  });

  test('taking it back keeps the session', () async {
    issuer.deletion['DELETE'] = (HttpStatus.noContent, null);
    final phone = await signedIn();
    var told = 0;
    phone.addListener(() => told++);

    await phone.keepAccount();

    expect(told, 1);
    expect(phone.signedIn, isTrue);
  });

  test('taking it back with an ended session signs out', () async {
    issuer.deletion['DELETE'] = (HttpStatus.unauthorized, null);
    final phone = await signedIn();

    await phone.keepAccount();

    expect(phone.signedIn, isFalse);
  });

  test('nothing is taken back once erasing has begun', () async {
    issuer.deletion['DELETE'] = (
      HttpStatus.conflict,
      {'reason': 'account_erasing'},
    );
    final phone = await signedIn();

    await expectLater(phone.keepAccount(), refused(DeletionRefusal.erasing));
    expect(phone.signedIn, isTrue);
  });
}
