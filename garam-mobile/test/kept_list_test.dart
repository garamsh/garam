import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

/// A case of the specification's vectors: a list that adds devices and
/// then removes one, each entry kept by the rules.
final _vectors = jsonDecode(
  File('../specs/remote-devices/vectors/list.json').readAsStringSync(),
) as Map<String, Object?>;

final _case = () {
  return (_vectors['cases']! as List<Object?>)
      .cast<Map<String, Object?>>()
      .firstWhere((one) {
        if (one['refused'] != null) return false;
        final entries = _signed(one['entries']);
        return entries.length >= 3 && _ops(entries).contains('remove');
      });
}();

List<Signed> _signed(Object? list) =>
    (list! as List<Object?>).map(Signed.of).toList();

Map<String, Object?> _document(Signed entry) =>
    jsonDecode(utf8.decode(entry.document)) as Map<String, Object?>;

List<Object?> _ops(List<Signed> entries) => [
  for (final entry in entries) _document(entry)['op'],
];

final _entries = _signed(_case['entries']);
final _account = _document(_entries.first)['account']! as String;
final _list = DeviceList.read(_account, _entries);

/// The device of the first entry, which is in the list to its end.
final _own = Hash.read(_document(_entries.first)['signer']);

class _Store implements ListStore {
  KeptList? kept;
  var written = 0;

  Pending? beginning;
  @override
  Future<Pending?> pending() async => beginning;
  @override
  Future<void> keepPending(Pending? pending) async => beginning = pending;

  @override
  Future<KeptList?> read() async => kept;

  @override
  Future<void> write(KeptList list) async {
    written++;
    kept = list;
  }

  @override
  Future<void> clear() async => kept = named = null;

  String? named;
  @override
  Future<String?> confirmed() async => named;
  @override
  Future<void> confirm(String account) async => named = account;
  @override
  Future<void> unconfirm() async => named = null;
}

/// Where a list of [entries] stands. Where they keep no rule it is a hash
/// that no kept list has.
Hash _newestOf(String account, List<Signed> entries) {
  try {
    return DeviceList.read(account, entries).newest;
  } on Refusal {
    return Hash.random();
  }
}

/// A key that keeps what it was asked to sign.
class _Watched implements SigningKey {
  final _key = SoftwareKey();
  final signed = <Uint8List>[];

  @override
  Uint8List get publicKey => _key.publicKey;

  @override
  Future<Uint8List> sign(Uint8List message) {
    signed.add(message);
    return _key.sign(message);
  }
}

/// garam with [entries], answering one a page.
class _Garam {
  _Garam(this.entries);

  List<Signed> entries;
  String account = _account;
  String? listId;
  final asked = <String>[];
  Object? claimed;

  /// The browsers' leavings garam hands out with its devices.
  List<Signed> leavings = [];

  /// Waited on before an answer of where the list stands.
  Future<void>? gate;

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    asked.add('$method $path');
    final uri = Uri.parse(path);
    if (uri.path == '/v1/me/remote') {
      await gate;
      return (
        200,
        <String, Object?>{
          'account': account,
          'session': 'session-1',
          'list': {
            'id': listId ?? _list.id.text,
            'hash': _newestOf(account, entries).text,
            'sequence': entries.length,
          },
        },
      );
    }
    if (method == 'PUT') {
      claimed = body;
      return (204, <String, Object?>{});
    }
    if (uri.path == '/v1/me/remote/devices') {
      return (
        200,
        <String, Object?>{
          'devices': [
            for (final leaving in leavings) {'leaving': leaving.json},
          ],
        },
      );
    }
    final after = int.parse(uri.queryParameters['after']!);
    final at = int.parse(uri.queryParameters['pageToken'] ?? '$after');
    return (
      200,
      <String, Object?>{
        'entries': [if (at < entries.length) entries[at].json],
        if (at + 1 < entries.length) 'nextPageToken': '${at + 1}',
      },
    );
  }
}

void main() {
  late _Store store;
  late _Garam garam;
  late List<String> destroyed;
  late int peersForgotten;
  final identity = _Watched();

  ListFollower follower() => ListFollower(
    relay: Relay(garam.call),
    store: store,
    identity: (_) async => identity,
    destroyKeys: (account) async => destroyed.add(account),
    forgetPeers: () async => peersForgotten++,
  );

  setUp(() {
    store = _Store();
    garam = _Garam(_entries);
    destroyed = [];
    peersForgotten = 0;
  });

  void keep(int entries, [Hash? own]) => store.kept = (
    account: _account,
    own: own ?? _own,
    entries: _entries.sublist(0, entries),
    leavings: const [],
    forked: false,
  );

  test(
    'a follow settles a new list first, and goes on where that fails',
    () async {
      keep(_entries.length);
      var settled = 0;
      final follower = ListFollower(
        relay: Relay(garam.call),
        store: store,
        identity: (_) async => identity,
        destroyKeys: (account) async => destroyed.add(account),
        forgetPeers: () async => peersForgotten++,
        settle: () async {
          expect(garam.asked, isEmpty);
          settled++;
          throw const FormatException('not heard');
        },
      );

      expect(await follower.follow(), isNotNull);
      expect(settled, 1);
      expect(garam.asked, isNotEmpty);
    },
  );

  test('a phone in no list asks garam nothing', () async {
    expect(await follower().follow(), isNull);
    expect(garam.asked, isEmpty);
  });

  test('takes every page of what was added, keeps it and claims', () async {
    keep(1);

    final followed = await follower().follow();

    expect(followed!.list.newest, _list.newest);
    expect(store.kept!.entries, hasLength(_entries.length));
    final claim = Signed.of(garam.claimed);
    expect(_document(claim), containsPair('session', 'session-1'));
    expect(_document(claim), containsPair('device', _own.text));
    expect(garam.asked.last, 'PUT /v1/me/remote/devices/${_own.text}/session');
  });

  test('nothing new is not written again', () async {
    keep(_entries.length);

    await follower().follow();

    expect(store.written, 0);
    expect(garam.claimed, isNotNull);
  });

  test('an entry that keeps no rule is not taken', () async {
    keep(1);
    // One that skips the third.
    garam.entries = [..._entries.take(2), _entries[3]];

    final followed = await follower().follow();

    expect(followed!.list.sequence, 2);
    expect(store.kept!.entries, hasLength(2));
  });

  test('another account or a list begun anew changes nothing', () async {
    for (final change in <void Function()>[
      () => garam.account = 'grn:example/iam/user/1',
      () => garam.listId = Hash.random().text,
    ]) {
      garam = _Garam(_entries);
      keep(1);
      change();

      final followed = await follower().follow();

      expect(followed!.list.sequence, 1);
      expect(garam.asked, ['GET /v1/me/remote']);
    }
  });

  test('a phone that was removed deletes its keys and the list', () async {
    final removed = Hash.read(
      _document(
        _entries.firstWhere((entry) => _document(entry)['op'] == 'remove'),
      )['device'],
    );
    keep(2, removed);

    expect(await follower().follow(), isNull);

    expect(destroyed, [_account]);
    expect(peersForgotten, 1);
    expect(store.kept, isNull);
    expect(garam.claimed, isNull);
  });

  test('a follow waits for the one before it', () async {
    keep(1);
    final open = Completer<void>();
    garam.gate = open.future;

    final first = follower().follow();
    final second = follower().follow();
    await pumpEventQueue();
    expect(garam.asked, hasLength(1));

    open.complete();
    await Future.wait([first, second]);
  });

  test('a follow still out writes nothing over a sign-out', () async {
    keep(1);
    final open = Completer<void>();
    garam.gate = open.future;

    final following = follower().follow();
    final forgetting = forgetList(store, () async => destroyed.add('all'));
    await pumpEventQueue();
    open.complete();
    await Future.wait([following, forgetting]);

    expect(store.kept, isNull);
    expect(destroyed, ['all']);
  });

  test('keys that are not destroyed are tried again unasked', () async {
    final removed = Hash.read(
      _document(
        _entries.firstWhere((entry) => _document(entry)['op'] == 'remove'),
      )['device'],
    );
    keep(2, removed);
    final failing = ListFollower(
      relay: Relay(garam.call),
      store: store,
      identity: (_) async => identity,
      destroyKeys: (_) async => throw StateError('no keystore'),
      forgetPeers: () async {},
    );

    await expectLater(failing.follow(), throwsStateError);
    expect(store.kept!.entries, hasLength(_entries.length));
    garam.asked.clear();

    expect(await follower().follow(), isNull);
    expect(garam.asked, isEmpty);
    expect(destroyed, [_account]);
    expect(store.kept, isNull);
  });

  test('a removal that no listed device signed touches no key', () async {
    keep(_entries.length);
    final forged = await DeviceList.read(
      _account,
      _entries,
    ).signRemove(_own, 0, _own, SoftwareKey());
    garam.entries = [..._entries, forged];

    final followed = await follower().follow();

    expect(followed!.standing, Standing.behind);
    expect(destroyed, isEmpty);
    expect(store.kept!.entries, hasLength(_entries.length));
  });

  test('a list that ends earlier than this one is seen', () async {
    keep(_entries.length);
    garam.entries = _entries.sublist(0, 2);

    final followed = await follower().follow();

    expect(followed!.standing, Standing.behind);
    expect(followed.list.sequence, _entries.length);
    expect(store.written, 0);
  });

  // Whether the entry in another's place comes among those that are asked
  // for, or only as the whole list is read.
  for (final among in [true, false]) {
    test('a list that parted is never claimed (among new: $among)', () async {
      final forks = (_vectors['cases']! as List<Object?>)
          .cast<Map<String, Object?>>()
          .firstWhere((one) => one['refused'] == 'fork');
      final entries = _signed(forks['entries']);
      final fork = entries.removeLast();
      final at = (_document(fork)['sequence']! as int) - 1;
      final account = _document(entries.first)['account']! as String;
      store.kept = (
        account: account,
        own: Hash.read(_document(entries.first)['signer']),
        entries: entries,
        leavings: const [],
        forked: false,
      );
      garam
        ..account = account
        ..listId = DeviceList.read(account, entries).id.text
        ..entries = [...among ? entries : entries.take(at), fork];

      final followed = await follower().follow();

      expect(followed!.standing, Standing.forked);
      expect(garam.claimed, isNull);
      expect(store.kept!.forked, isTrue);
      garam.asked.clear();
      expect((await follower().follow())!.standing, Standing.forked);
      expect(garam.asked, ['GET /v1/me/remote']);
      // Whose the list is comes before that it parted.
      garam.account = 'grn:example/iam/user/2';
      expect((await follower().follow())!.standing, Standing.otherAccount);
      expect(store.named, 'grn:example/iam/user/2');
    });
  }

  test('the account that garam names is written down', () async {
    keep(_entries.length);

    await follower().follow();

    expect(store.named, _account);
  });

  test('a claim is signed by the identity key of the phone', () async {
    keep(_entries.length);

    final followed = await follower().follow();

    expect(followed!.standing, Standing.latest);
    final claim = Signed.of(garam.claimed).document;
    final signed = identity.signed.last;
    expect(signed.sublist(signed.length - claim.length), claim);
  });

  test('a browser that left is kept as such', () async {
    final leaving = jsonDecode(
      File('../specs/remote-devices/vectors/leaving.json').readAsStringSync(),
    ) as Map<String, Object?>;
    final entries = _signed(leaving['entries']);
    final one = (leaving['cases']! as List<Object?>)
        .cast<Map<String, Object?>>()
        .firstWhere((one) => one['refused'] == null);
    final account = leaving['account']! as String;
    store.kept = (
      account: account,
      own: Hash.read(_document(entries.first)['signer']),
      entries: entries,
      leavings: const [],
      forked: false,
    );
    garam
      ..account = account
      ..listId = DeviceList.read(account, entries).id.text
      ..entries = entries
      ..leavings = [Signed.of(one['leaving'])];

    await follower().follow();

    expect(store.kept!.leavings, hasLength(1));
    final again = await follower().follow();
    expect(again!.list.hasLeft(Hash.read(one['device'])), isTrue);
  });

  test('pages without end stop at a hundred', () async {
    var asked = 0;
    final relay = Relay((method, path, [body]) async {
      asked++;
      return (
        200,
        // The fake ends by itself, so that no stop fails the test.
        <String, Object?>{
          'entries': <Object?>[],
          if (asked < 200) 'nextPageToken': '$asked',
        },
      );
    });

    await expectLater(
      relay.entries(_list.id, after: 0),
      throwsA(isA<RelayRefused>()),
    );
    expect(asked, 100);
  });

  test('an answer out of form is a refusal of garam', () async {
    for (final body in <Map<String, Object?>>[
      {},
      {'account': 1, 'session': 's'},
      {'account': 'a', 'session': 's', 'list': 'x'},
      {
        'account': 'a',
        'session': 's',
        'list': {'id': 'x', 'hash': 'x', 'sequence': 1},
      },
      {'entries': 'x'},
      {
        'entries': [1],
      },
    ]) {
      final relay = Relay((method, path, [body_]) async => (200, body));
      await expectLater(
        body.containsKey('entries')
            ? relay.entries(_list.id, after: 0)
            : relay.state(),
        throwsA(isA<RelayRefused>()),
        reason: '$body',
      );
    }
  });

  test('a sign-out leaves the wrong numbers noted', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    FlutterSecureStorage.setMockInitialValues({});
    await SecureTriesStore().write(
      Tries.read({
        'wrong': [1, 2],
        'until': 3,
      }),
    );

    final kept = await Directory.systemTemp.createTemp('pending');
    addTearDown(() => kept.delete(recursive: true));
    final store = SecureListStore(
      directory: () async => Directory('${kept.path}/peers'),
    );
    await store.keepPending((
      account: 'mine',
      entry: Signed(Uint8List.fromList([1]), Uint8List.fromList([2])),
      replaces: Hash.random(),
    ));
    final waiting = (await store.pending())!;
    expect(waiting.account, 'mine');
    expect(waiting.entry.document, [1]);
    expect(waiting.replaces, isNotNull);

    await forgetList(store, () async {});

    // The record of a new list goes with the list.
    expect(await store.pending(), isNull);

    expect((await SecureTriesStore().read()).json, {
      'wrong': [1, 2],
      'until': 3,
    });
  });
}
