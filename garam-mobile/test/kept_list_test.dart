import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

/// A case of the specification's vectors: a list that adds devices and
/// then removes one, each entry kept by the rules.
final _case = () {
  final vectors = jsonDecode(
    File('../specs/remote-devices/vectors/list.json').readAsStringSync(),
  ) as Map<String, Object?>;
  return (vectors['cases']! as List<Object?>)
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

  @override
  Future<KeptList?> read() async => kept;

  @override
  Future<void> write(KeptList list) async {
    written++;
    kept = list;
  }

  @override
  Future<void> clear() async => kept = null;
}

/// garam with [entries], answering one a page.
class _Garam {
  _Garam(this.entries);

  List<Signed> entries;
  String account = _account;
  String? listId;
  final asked = <String>[];
  Object? claimed;

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    asked.add('$method $path');
    final uri = Uri.parse(path);
    if (uri.path == '/v1/me/remote') {
      return (
        200,
        <String, Object?>{
          'account': account,
          'session': 'session-1',
          'list': {
            'id': listId ?? _list.id.text,
            'hash': _list.newest.text,
            'sequence': entries.length,
          },
        },
      );
    }
    if (method == 'PUT') {
      claimed = body;
      return (204, <String, Object?>{});
    }
    final after = int.parse(uri.queryParameters['after']!);
    final at = int.parse(uri.queryParameters['pageToken'] ?? '$after');
    return (
      200,
      <String, Object?>{
        'entries': [entries[at].json],
        if (at + 1 < entries.length) 'nextPageToken': '${at + 1}',
      },
    );
  }
}

void main() {
  late _Store store;
  late _Garam garam;
  late List<String> destroyed;
  final identity = SoftwareKey();

  ListFollower follower() => ListFollower(
    relay: Relay(garam.call),
    store: store,
    identity: (_) async => identity,
    destroyKeys: (account) async => destroyed.add(account),
  );

  setUp(() {
    store = _Store();
    garam = _Garam(_entries);
    destroyed = [];
  });

  void keep(int entries, [Hash? own]) => store.kept = (
    account: _account,
    own: own ?? _own,
    entries: _entries.sublist(0, entries),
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
    garam.entries = [..._entries.take(2), _entries.first];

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
    expect(store.kept, isNull);
    expect(garam.claimed, isNull);
  });
}
