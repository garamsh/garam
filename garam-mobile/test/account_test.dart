import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/draft_store.dart';
import 'package:garam_mobile/auth/account.dart';
import 'package:garam_mobile/auth/dpop.dart';
import 'package:garam_mobile/auth/first_run.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/token_vault.dart';
import 'package:garam_mobile/inbox/mail_marks.dart';
import 'package:shared_preferences_platform_interface/in_memory_shared_preferences_async.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';

import 'fake_issuer.dart';

import '../demo/fake_shelf.dart';

void main() {
  late FakeIssuer issuer;
  late MemoryVault vault;
  late FakeKey key;
  late DateTime now;
  late FakeIdentity identity;
  late int forgot;
  late int changed;
  late DraftStore drafts;

  Account account() => Account(
    endpoint: issuer.origin,
    vault: vault,
    key: key,
    identity: identity,
    now: () => now,
    patience: const Duration(milliseconds: 300),
    forgetDevice: () async => forgot++,
    sessionChanged: () => changed++,
    drafts: drafts,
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
    forgot = 0;
    changed = 0;
    drafts = DraftStore(MemoryShelf());
  });
  tearDown(() => issuer.stop());

  test('a token good for a while is used as it is', () async {
    final phone = await signedIn();

    expect(await phone.accessToken(), 'access-0');
    expect(issuer.received, isEmpty);
  });

  test('a call of the API renews a token garam has ended, once', () async {
    final phone = await signedIn();
    issuer.over.add('Bearer access-0');
    issuer.people['Bearer access-1'] = 'grn:person:sam';

    final (status, body) = await phone.callApi('GET', '/v1/me');

    expect(status, 200);
    expect(body['grn'], 'grn:person:sam');
    expect(vault.kept!.access, 'access-1');
  });

  test('a stream is opened with a renewed token where garam asks', () async {
    final phone = await signedIn();
    issuer.over.add('Bearer access-0');
    issuer.people['Bearer access-1'] = 'grn:person:sam';

    final stream = await phone.openStream('/v1/me');

    expect(await utf8.decodeStream(stream), contains('grn:person:sam'));
    expect(vault.kept!.access, 'access-1');
  });

  test('no stream is made of an answer that is not one', () async {
    final phone = await signedIn();
    issuer.over.addAll(['Bearer access-0', 'Bearer access-1']);

    await expectLater(
      phone.openStream('/v1/me'),
      throwsA(isA<StreamRefused>().having((e) => e.status, 'status', 401)),
    );
  });

  test('a second refusal of a token is answered as it is', () async {
    final phone = await signedIn();
    issuer.over.addAll(['Bearer access-0', 'Bearer access-1']);

    final (status, _) = await phone.callApi('GET', '/v1/me');

    expect(status, 401);
    expect(vault.kept!.access, 'access-1');
  });

  test('a renewal that fails leaves a call to be tried again', () async {
    final phone = await signedIn();
    now = now.add(const Duration(hours: 2));
    issuer.refusal = 'temporarily_unavailable';

    await expectLater(
      phone.callApi('GET', '/v1/me'),
      throwsA(isA<IOException>()),
    );
  });

  test('a call is not sent again once its session is over', () async {
    final phone = await signedIn();
    issuer
      ..over.add('Bearer access-0')
      ..held.add('/api/v1/me');
    final call = expectLater(
      phone.callApi('GET', '/v1/me'),
      throwsA(isA<SignInFailed>()),
    );
    while (issuer.received.isEmpty) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
    }

    await phone.signOut();
    await phone.signIn('sam', 'a password');
    issuer.release.complete();

    await call;
    expect(
      issuer.received.where((got) => got.path == '/api/v1/me'),
      hasLength(1),
    );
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
    // A session that ran out leaves the device as it is.
    expect(forgot, 0);
  });

  test('each session that begins or ends is told', () async {
    final phone = await signedIn();
    changed = 0;
    await phone.signIn('sam', 'a long password');
    expect(changed, 1);
    now = now.add(const Duration(hours: 2));
    issuer.refusal = 'invalid_grant';

    await phone.accessToken();

    expect(changed, 2);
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
    expect(forgot, 1);
  });

  test('who the last session was is not kept for the next one', () async {
    final phone = await signedIn();
    issuer
      ..people['Bearer access-app'] = 'grn:person:kim'
      ..held.add('/api/v1/me');
    final read = phone.deletion();
    while (!issuer.received.any((got) => got.path == '/api/v1/me')) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
    }

    await phone.signOut();
    await phone.signIn('kim', 'a password');
    issuer.release.complete();
    await read;

    await phone.signInAgain('kim', 'a password');
  });

  test('a sign-out is told of as it is pressed, and as it ends', () async {
    final phone = await signedIn();
    issuer.held.add('/api/v1/auth/logout');
    final told = <bool>[];
    phone.addListener(() => told.add(phone.leaving));

    final left = phone.signOut();

    expect(phone.leaving, isTrue);
    expect(told, [true]);
    // The session and the keys stay until garam was asked to end it.
    expect(phone.signedIn, isTrue);
    await left;
    expect(told.last, isFalse);
    expect(phone.leaving, isFalse);
    expect(phone.signedIn, isFalse);
  });

  test('signing out forgets what was done with organizations\' mail', () async {
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
    const marks = MailMarks();
    final phone = await signedIn();
    await marks.mark(['pc:orgmail:a'], {'read': true});

    await phone.signOut();

    expect(await marks.read(), isEmpty);
  });

  test(
    'words not saved go with a sign-out, and before another sign-in',
    () async {
      const draft = (
        baseTitle: '회의',
        baseBody: '처음',
        version: 1,
        title: '회의',
        body: '처음 더',
      );
      final phone = await signedIn();
      final open = drafts.slot('a', '1');
      await open.write(draft);

      await phone.signOut();
      expect(await drafts.all(), isEmpty);
      // A screen that was still open writes nothing back.
      await open.write(draft);
      expect(await drafts.all(), isEmpty);

      // One left behind by a deletion that failed goes before the next.
      await drafts.slot('a', '1').write(draft);
      await phone.signIn('sam', 'a long password');
      expect(await drafts.all(), isEmpty);
    },
  );

  test('signing out forgets the session where garam is not reached', () async {
    final phone = await signedIn();
    await issuer.stop();

    await phone.signOut();

    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
  });

  test('an app closed while signing out stays signed out', () async {
    final phone = await signedIn();
    issuer.held.add('/api/v1/auth/logout');
    // Left waiting on garam, as where the app is closed now.
    unawaited(phone.signOut());
    while (issuer.received.isEmpty) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
    }
    expect(vault.leaving, isTrue);
    expect(vault.kept, isNotNull);

    final next = account();
    await next.open(firstRun: false);

    expect(next.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(key.deleted, isTrue);
    expect(forgot, 1);
    expect(vault.leaving, isFalse);
  });

  test('a session that would not go is deleted at the next launch', () async {
    final phone = await signedIn();
    vault.uncleared = 1;

    await expectLater(phone.signOut(), throwsException);

    // The device is taken away all the same.
    expect(forgot, 1);
    expect(vault.leaving, isTrue);

    final next = account();
    await next.open(firstRun: false);

    expect(next.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(vault.leaving, isFalse);
  });

  test('a sign-in after a sign-out left unfinished is kept', () async {
    vault.leaving = true;
    final phone = account();
    vault.usable = false;
    await phone.open(firstRun: false);
    vault.usable = true;

    await phone.signIn('sam', 'a long password');
    final next = account();
    await next.open(firstRun: false);

    expect(next.signedIn, isTrue);
  });

  test('a sign-in during a sign-out deletes what was to go first', () async {
    final phone = await signedIn();
    issuer.held.add('/api/v1/auth/logout');
    final left = phone.signOut();
    while (issuer.received.isEmpty) {
      await Future<void>.delayed(const Duration(milliseconds: 10));
    }

    await phone.signIn('sam', 'a long password');
    await left;

    expect(forgot, 1);
    expect(vault.leaving, isFalse);
    expect(phone.signedIn, isTrue);
    expect(vault.kept, isNotNull);
    // The new session is bound to it.
    expect(key.deleted, isFalse);
  });

  test('a sign-in finishes a sign-out another end overtook', () async {
    final phone = account();
    await phone.open(firstRun: false);
    vault.leaving = true;

    await phone.signIn('sam', 'a long password');

    expect(forgot, 1);
    expect(vault.leaving, isFalse);
    expect(vault.kept, isNotNull);
  });

  test('device keys that would not go go at the next launch', () async {
    var fails = 1;
    Account phone() => Account(
      endpoint: issuer.origin,
      vault: vault,
      key: key,
      identity: identity,
      now: () => now,
      patience: const Duration(milliseconds: 300),
      forgetDevice: () async {
        if (fails-- > 0) throw Exception('keystore');
        forgot++;
      },
    );
    await signedIn();
    final leaving = phone();
    await leaving.open(firstRun: false);

    await leaving.signOut();
    expect(vault.leaving, isTrue);

    await phone().open(firstRun: false);
    expect(forgot, 1);
    expect(vault.leaving, isFalse);
  });

  test('a first run waits for a store it can use, and reads nothing', () async {
    await signedIn();
    vault.usable = false;
    var told = false;
    final phone = account();
    await openAccount(
      phone,
      ran: () async => null,
      setRan: () async => told = true,
    );
    expect(phone.signedIn, isFalse);

    await expectLater(
      phone.signIn('sam', 'a long password'),
      throwsA(isA<SignInRefused>()),
    );
    expect(issuer.received, isEmpty);
    expect(vault.kept, isNotNull);

    vault.usable = true;
    await phone.signIn('sam', 'a long password');
    expect(forgot, 1);
    expect(told, isTrue);
    expect(phone.signedIn, isTrue);

    // The next launch is no first run, and keeps what was signed in.
    final next = account();
    await openAccount(
      next,
      ran: () async => told,
      setRan: () async => told = true,
    );
    expect(next.signedIn, isTrue);
    expect(forgot, 1);
  });

  test('a store that cannot be used loses nothing on a first run', () async {
    await signedIn();
    vault
      ..usable = false
      ..known = 'mark';
    var told = false;

    await openAccount(
      account(),
      ran: () async => null,
      setRan: () async => told = true,
    );

    expect(vault.kept, isNotNull);
    expect(vault.known, 'mark');
    expect(key.deleted, isFalse);
    expect(forgot, 0);
    expect(told, isFalse);
  });

  test('a first run deletes what an earlier install left', () async {
    await signedIn();
    var told = false;

    await openAccount(
      account(),
      ran: () async => null,
      setRan: () async => told = true,
    );

    expect(vault.kept, isNull);
    expect(forgot, 1);
    expect(told, isTrue);
  });

  for (final path in ['/api/v1/auth/logout', '/api/oauth/token']) {
    test('signing out does not wait on an unanswered $path', () async {
      final phone = await signedIn();
      if (path.endsWith('token')) now = now.add(const Duration(hours: 2));
      issuer.held.add(path);

      await phone.signOut().timeout(const Duration(seconds: 5));

      expect(vault.kept, isNull);
      expect(phone.signedIn, isFalse);
    });
  }

  test('a refresh that answers late leaves a later session', () async {
    final phone = await signedIn();
    now = now.add(const Duration(minutes: 59, seconds: 30));
    issuer.held.add('/api/oauth/token');
    final refreshed = phone.accessToken();

    await phone.signIn('sam', 'a long password');
    issuer.release.complete();

    expect(await refreshed, isNull);
    expect(vault.kept!.access, 'access-app');
  });

  test('a refresh is not waited on for ever', () async {
    final phone = await signedIn();
    now = now.add(const Duration(hours: 2));
    issuer.held.add('/api/oauth/token');

    await expectLater(
      phone.accessToken().timeout(
        const Duration(seconds: 5),
        onTimeout: () {
          fail('the refresh was waited on');
        },
      ),
      throwsA(isA<TimeoutException>()),
    );
    expect(vault.kept, isNotNull);
  });

  test('a refresh given up on never reaches garam afterwards', () async {
    final phone = await signedIn();
    now = now.add(const Duration(hours: 2));
    key.held = Completer<void>();

    await expectLater(phone.accessToken(), throwsA(isA<TimeoutException>()));
    key.held!.complete();
    await Future<void>.delayed(const Duration(milliseconds: 200));

    expect(issuer.received, isEmpty);
  });

  test('a username already taken is said as such', () async {
    issuer.refused = (409, null);
    final phone = account();
    await phone.open(firstRun: false);

    await expectLater(
      phone.register('sam', 'a long password'),
      throwsA(
        isA<SignInRefused>().having(
          (e) => e.why,
          'why',
          SignInRefusal.nameTaken,
        ),
      ),
    );
    expect(issuer.received.last.json['register'], {
      'username': 'sam',
      'password': 'a long password',
      'ageConfirmed': true,
    });
  });

  test(
    'a code is asked naming the sign-ins known, and makes the account',
    () async {
      vault.known = 'known-0';
      final phone = account();
      await phone.open(firstRun: false);

      final code = await phone.mailCode('sam@example.com');
      expect(issuer.received.last.json, {
        'email': 'sam@example.com',
        'known': 'known-0',
      });
      await code.use('12345678', password: 'a long password', name: 'Sam');

      expect(phone.signedIn, isTrue);
      expect(issuer.received.last.json['emailCode'], {
        'email': 'sam@example.com',
        'flow': 'flow-1',
        'code': '12345678',
        'password': 'a long password',
        'nickname': 'Sam',
        'ageConfirmed': true,
      });
    },
  );

  for (final (status, reason, why) in [
    (401, 'code_rejected', SignInRefusal.codeRejected),
    (409, 'account_exists', SignInRefusal.accountExists),
    (409, 'account_absent', SignInRefusal.accountAbsent),
    (409, 'account_elsewhere', SignInRefusal.elsewhere),
  ]) {
    test('a code answered $reason is said so', () async {
      final phone = account();
      await phone.open(firstRun: false);
      final code = await phone.mailCode('sam@example.com');
      issuer.refused = (status, reason);

      await expectLater(
        code.use('12345678', password: 'a long password', name: 'Sam'),
        throwsA(isA<SignInRefused>().having((e) => e.why, 'why', why)),
      );
      expect(phone.signedIn, isFalse);
    });
  }

  test('a reset sends no name', () async {
    final phone = account();
    await phone.open(firstRun: false);
    final code = await phone.mailCode('sam@example.com');

    await code.use('12345678', password: 'a long password');

    expect(issuer.received.last.json['emailCode'], isNot(contains('nickname')));
  });

  test('a reset garam fails on may have changed the password', () async {
    final phone = account();
    await phone.open(firstRun: false);
    final code = await phone.mailCode('sam@example.com');
    issuer.refused = (503, 'anything');

    await expectLater(
      code.use('12345678', password: 'a long password'),
      throwsA(
        isA<SignInRefused>().having(
          (e) => e.why,
          'why',
          SignInRefusal.passwordUnsure,
        ),
      ),
    );
  });

  test('a reset with no answer may have changed the password', () async {
    final phone = Account(
      endpoint: issuer.origin,
      vault: vault,
      key: key,
      identity: identity,
      signInPatience: const Duration(milliseconds: 300),
    );
    await phone.open(firstRun: false);
    final code = await phone.mailCode('sam@example.com');
    issuer.held.add('/api/v1/auth/app/session');

    await expectLater(
      code.use('12345678', password: 'a long password'),
      throwsA(
        isA<SignInRefused>().having(
          (e) => e.why,
          'why',
          SignInRefusal.passwordUnsure,
        ),
      ),
    );
  });

  for (final (status, reason, why) in [
    (409, 'mail_unconfigured', SignInRefusal.mailOff),
    (400, 'invalid', SignInRefusal.notAddress),
  ]) {
    test('a code not mailed for $status says why', () async {
      final phone = account();
      await phone.open(firstRun: false);
      issuer.codeRefused = (status, reason);

      await expectLater(
        phone.mailCode('sam@example.com'),
        throwsA(isA<SignInRefused>().having((e) => e.why, 'why', why)),
      );
    });
  }

  test('accounts made elsewhere are named, and another is asked for', () async {
    final phone = account();
    await phone.open(firstRun: false);
    final code = await phone.mailCode('sam@example.com');
    issuer
      ..refused = (409, 'account_elsewhere')
      ..accounts = ['google', 'a kind added later'];
    await expectLater(
      code.use('12345678', password: 'a long password', name: 'Sam'),
      throwsA(
        isA<SignInRefused>().having((e) => e.accounts, 'accounts', {
          SignInWith.google,
        }),
      ),
    );
    issuer.refused = null;

    await code.use(
      '12345678',
      password: 'a long password',
      name: 'Sam',
      separate: true,
    );

    expect(
      issuer.received.last.json['emailCode'],
      containsPair('separate', true),
    );
    expect(phone.signedIn, isTrue);
  });

  test('the age is said with a provider only where it was confirmed', () async {
    final phone = account();
    await phone.open(firstRun: false);

    await phone.signInWith(SignInWith.google, aged: true);

    expect(issuer.received.last.json['google'], {
      'idToken': 'id-token',
      'ageConfirmed': true,
    });
  });

  test('a refusal that answers late ends no later session', () async {
    final phone = await signedIn();
    now = now.add(const Duration(minutes: 59, seconds: 30));
    issuer.refusal = 'invalid_grant';
    issuer.held.add('/api/oauth/token');
    final refreshed = phone.accessToken();

    await phone.signIn('sam', 'a long password');
    issuer.release.complete();

    expect(await refreshed, isNull);
    expect(vault.kept!.access, 'access-app');
    expect(phone.signedIn, isTrue);
  });

  test('a sign-out that ends late leaves a later session', () async {
    final phone = await signedIn();
    issuer.held.add('/api/v1/auth/logout');

    final left = Future.wait([phone.signOut(), phone.signOut()]);
    await phone.signIn('sam', 'a long password');
    await left;

    expect(vault.kept!.access, 'access-app');
    expect(phone.signedIn, isTrue);
    expect(
      issuer.received.where((one) => one.path == '/api/v1/auth/logout'),
      hasLength(1),
    );
  });

  test('a clock an hour off is set right by the answer', () async {
    issuer.clock = now.add(const Duration(hours: 1));
    final phone = account();

    await phone.signIn('sam', 'a long password');

    expect(vault.kept, isNotNull);
  });

  test('a clock no answer can set right is named', () async {
    issuer.refused = (400, 'invalid_dpop_proof');
    final phone = account();

    await expectLater(
      phone.signIn('sam', 'a long password'),
      throwsA(
        isA<SignInRefused>().having((e) => e.why, 'why', SignInRefusal.clock),
      ),
    );
  });

  test('storage that fails to read once keeps the session', () async {
    vault.unread = 1;

    final phone = await signedIn();

    expect(phone.signedIn, isTrue);
  });

  test('storage that cannot be read now is left as it is', () async {
    vault.unread = 3;

    final phone = await signedIn();

    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNotNull);
    expect(key.deleted, isFalse);
  });

  test('what is kept and is no session is deleted', () async {
    vault.unread = 1;
    vault.readFault = const FormatException('not JSON');

    final phone = await signedIn();

    expect(phone.signedIn, isFalse);
    expect(vault.kept, isNull);
  });

  test('storage that takes no write is emptied and written', () async {
    vault.unwritten = 1;
    final phone = account();

    await phone.signIn('sam', 'a long password');

    expect(vault.kept!.access, 'access-app');
  });

  test('a mark that cannot be kept does not undo a sign-in', () async {
    vault.knownFails = true;
    final phone = account();

    await phone.signIn('sam', 'a long password');

    expect(vault.kept, isNotNull);
  });

  test('a new install deletes what an earlier one left', () async {
    await signedIn();
    vault.known = 'known-0';
    final reinstalled = account();

    await reinstalled.open(firstRun: true);

    expect(reinstalled.signedIn, isFalse);
    expect(vault.kept, isNull);
    expect(vault.known, isNull);
    expect(key.deleted, isTrue);
    expect(forgot, 1);
  });

  test('a later run keeps the session', () async {
    await signedIn();
    final again = account();

    await again.open(firstRun: false);

    expect(again.signedIn, isTrue);
  });

  test('a sign-in overtaken by a later one is ended, not kept', () async {
    final asked = Completer<void>();
    final answer = Completer<void>();
    issuer.before = (got) async {
      final first = got.body.contains('anna');
      if (first) {
        asked.complete();
        await answer.future;
      }
      issuer.access = first ? 'access-anna' : 'access-ben';
    };
    final phone = account();
    await phone.open(firstRun: false);

    final earlier = expectLater(
      phone.signIn('anna', 'a long password'),
      throwsA(isA<SignInRefused>()),
    );
    await asked.future;
    await phone.signIn('ben', 'a long password');
    answer.complete();
    await earlier;

    expect(vault.kept!.access, 'access-ben');
    final last = issuer.received.last;
    expect(last.path, '/api/v1/auth/logout');
    expect(last.headers.value('authorization'), 'Bearer access-anna');
  });

  /// A garam that takes requests and answers none. Each entry completes
  /// when its connection is cut.
  Future<(String, List<Future<void>>)> silent() async {
    final server = await ServerSocket.bind(InternetAddress.loopbackIPv4, 0);
    addTearDown(server.close);
    final connections = <Future<void>>[];
    server.listen((socket) {
      final cut = Completer<void>();
      connections.add(cut.future);
      addTearDown(socket.destroy);
      void done([Object? _]) {
        if (!cut.isCompleted) cut.complete();
      }

      socket.listen((_) {}, onDone: done, onError: done);
    });
    return ('http://127.0.0.1:${server.port}', connections);
  }

  Account quiet(String origin) => Account(
    endpoint: origin,
    vault: vault,
    key: key,
    identity: identity,
    now: () => now,
    patience: const Duration(milliseconds: 300),
    signInPatience: const Duration(milliseconds: 300),
    openPatience: const Duration(milliseconds: 300),
  );

  Matcher refusedAs(SignInRefusal why) =>
      throwsA(isA<SignInRefused>().having((e) => e.why, 'why', why));

  for (final (what, why, ask) in [
    (
      'a sign-in',
      SignInRefusal.unreachable,
      (Account phone) => phone.signIn('sam', 'a long password'),
    ),
    (
      'a registration',
      SignInRefusal.unanswered,
      (Account phone) => phone.register('sam', 'a long password'),
    ),
  ]) {
    test('$what given up on is cut', () async {
      final (origin, connections) = await silent();

      await expectLater(ask(quiet(origin)), refusedAs(why));

      await connections.single.timeout(const Duration(seconds: 2));
    });
  }

  test('a stream that is not opened in time is cut', () async {
    final (origin, connections) = await silent();
    vault.kept = Tokens(
      access: 'a',
      accessEnds: now.add(const Duration(hours: 1)),
      refresh: 'r',
    );
    final phone = quiet(origin);
    await phone.open(firstRun: false);

    await expectLater(
      phone.openStream('/v1/me'),
      throwsA(isA<HttpException>()),
    );

    await connections.single.timeout(const Duration(seconds: 2));
  });

  test('a stream follows no redirect', () async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    addTearDown(() => server.close(force: true));
    final asked = <String>[];
    server.listen((request) async {
      asked.add(request.uri.path);
      request.response
        ..statusCode = HttpStatus.found
        ..headers.set(HttpHeaders.locationHeader, '/elsewhere');
      await request.response.close();
    });
    vault.kept = Tokens(
      access: 'a',
      accessEnds: now.add(const Duration(hours: 1)),
      refresh: 'r',
    );
    final phone = quiet('http://127.0.0.1:${server.port}');
    await phone.open(firstRun: false);

    await expectLater(
      phone.openStream('/v1/me'),
      throwsA(isA<StreamRefused>().having((e) => e.status, 'status', 302)),
    );

    expect(asked, ['/api/v1/me']);
  });

  test('a stream asked for one session is none of the next', () async {
    final phone = await signedIn();
    issuer.people['Bearer access-0'] = 'grn:person:sam';
    issuer.held.add('/api/v1/me');

    final opening = phone.openStream('/v1/me');
    final refused = expectLater(opening, throwsA(isA<SignInFailed>()));
    await Future<void>.delayed(const Duration(milliseconds: 50));
    final before = phone.session;
    await phone.signOut();
    issuer.release.complete();
    await refused;

    expect(phone.session, isNot(before));
  });

  test('a refresh already sent is cut before the next one', () async {
    final (origin, connections) = await silent();
    vault.kept = Tokens(access: 'a', accessEnds: now, refresh: 'r');
    final phone = quiet(origin);
    await phone.open(firstRun: false);

    await expectLater(phone.accessToken(), throwsA(isA<TimeoutException>()));
    await connections.single.timeout(const Duration(seconds: 2));
    await expectLater(phone.accessToken(), throwsA(isA<TimeoutException>()));

    expect(connections, hasLength(2));
  });

  test('an address added too lately says so', () async {
    issuer.refused = (403, 'way_added_recently');

    await expectLater(
      account().signIn('sam', 'a long password'),
      refusedAs(SignInRefusal.addedRecently),
    );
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

    expect((await phone.offers()).ways, {SignInWith.google, SignInWith.apple});

    identity.supported = {SignInWith.google};
    expect((await phone.offers()).ways, {SignInWith.google});

    issuer.providers = <String>[];
    expect((await phone.offers()).ways, isEmpty);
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
