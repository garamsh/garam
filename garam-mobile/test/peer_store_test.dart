import 'dart:convert';
import 'dart:io';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/link/peer_state.dart';
import 'package:garam_remote/garam_remote.dart';

final _peer = Hash.read('B' * 42 + 'A');
final _other = Hash.read('C' * 42 + 'A');

void main() {
  late Directory directory;
  late FilePeerStore store;

  setUp(() async {
    FlutterSecureStorage.setMockInitialValues({'other': 'kept'});
    directory = await Directory.systemTemp.createTemp('peers');
    addTearDown(() => directory.delete(recursive: true));
    store = FilePeerStore(() async => directory);
  });

  PeerState state() => PeerState(
    own: _other,
    marks: const Marks(through: 1, known: 2),
    rows: [Row(2, until: 1, id: RandomId.random())],
    next: const {EnvelopeClass.kept: 3},
    lastAt: 4,
    waiting: [
      Waiting(
        number: 2,
        id: RandomId.random(),
        name: 'chat.write',
        data: {'text': '안녕하세요'},
        tried: true,
      ),
    ],
    inbox: [
      Received(
        number: 1,
        at: 2,
        id: RandomId.random(),
        name: 'receipt',
        answers: RandomId.random(),
        data: {'outcome': 'received'},
      ),
    ],
    confirmed: [_peer],
    keyDocument: Signed(utf8.encode('document'), utf8.encode('signature')),
  );

  Future<void> write(Hash peer, PeerState state) =>
      store.write(peer, state, since: store.cleared);

  File file(Hash peer, [int slot = 0]) =>
      File('${directory.path}/${peer.text}.$slot');

  /// As a write that the power ended leaves it.
  Future<void> tear(File file) async {
    final bytes = await file.readAsBytes();
    await file.writeAsBytes(bytes.sublist(0, bytes.length ~/ 2));
  }

  PeerState at(int time) => PeerState(own: _other, lastAt: time);

  test('what was written is what is read', () async {
    final written = state();

    await write(_peer, written);

    expect((await store.read(_peer))!.json, written.json);
    expect(await store.read(_other), isNull);
  });

  test('the two files are written over in turn', () async {
    for (var time = 1; time <= 5; time++) {
      await write(_peer, at(time));
      expect((await store.read(_peer))!.lastAt, time);
    }

    expect(directory.listSync(), hasLength(2));
  });

  test('a file half written leaves the one before it', () async {
    await write(_peer, at(1));
    await write(_peer, at(2));

    await tear(file(_peer, 1));

    expect((await store.read(_peer))!.lastAt, 1);
    await write(_peer, at(3));
    expect((await store.read(_peer))!.lastAt, 3);
    expect((await store.read(_peer))!.lastAt, 3);
  });

  test('two files that do not open are not read as new', () async {
    await write(_peer, at(1));
    await write(_peer, at(2));

    await tear(file(_peer));
    await tear(file(_peer, 1));

    await expectLater(store.read(_peer), throwsA(isA<StateLost>()));
  });

  test('no key is made while a file of the one before is here', () async {
    await write(_peer, state());
    await const FlutterSecureStorage().delete(key: 'peer-key');

    await expectLater(write(_other, state()), throwsA(isA<StateLost>()));

    expect(await const FlutterSecureStorage().read(key: 'peer-key'), isNull);
  });

  test('a file holds none of its words', () async {
    await write(_peer, state());

    for (final slot in [0, 1]) {
      final bytes = await file(_peer, slot).readAsBytes();
      expect(latin1.decode(bytes), isNot(contains('chat.write')));
    }
    expect(directory.listSync(), hasLength(2));
  });

  test('files that were changed are not read as new', () async {
    await write(_peer, state());
    for (final slot in [0, 1]) {
      final bytes = await file(_peer, slot).readAsBytes();
      bytes.last ^= 1;
      await file(_peer, slot).writeAsBytes(bytes);
    }

    await expectLater(store.read(_peer), throwsA(isA<StateLost>()));
  });

  test('a file put in another PC\'s place is not read', () async {
    await write(_peer, state());
    for (final slot in [0, 1]) {
      await file(_peer, slot).copy(file(_other, slot).path);
    }

    await expectLater(store.read(_other), throwsA(isA<StateLost>()));
  });

  test('a first write that was torn was never stored', () async {
    await write(_peer, at(1));
    await file(_peer, 1).delete();

    await tear(file(_peer));

    expect(await store.read(_peer), isNull);
    await write(_peer, at(2));
    expect((await store.read(_peer))!.lastAt, 2);
  });

  test('a lone second file that does not open is not read as new', () async {
    await write(_peer, at(1));
    await file(_peer).delete();

    await tear(file(_peer, 1));

    await expectLater(store.read(_peer), throwsA(isA<StateLost>()));
  });

  test('zeros where the bytes did not arrive are a torn write', () async {
    await write(_peer, at(1));
    await write(_peer, at(2));
    final length = await file(_peer, 1).length();

    await file(_peer, 1).writeAsBytes(List.filled(length, 0));

    expect((await store.read(_peer))!.lastAt, 1);
  });

  test('a file of a later format leaves the older one unread', () async {
    await write(_peer, at(1));
    await write(_peer, at(2));
    final bytes = await file(_peer, 1).readAsBytes();
    bytes.first = 2;

    await file(_peer, 1).writeAsBytes(bytes);

    await expectLater(store.read(_peer), throwsA(isA<StateLost>()));
    await expectLater(write(_peer, at(3)), throwsA(isA<StateLost>()));
  });

  test('a file whose key is gone is not read as new', () async {
    await write(_peer, state());
    await const FlutterSecureStorage().delete(key: 'peer-key');

    await expectLater(store.read(_peer), throwsA(isA<StateLost>()));
  });

  test('a write that cannot be stored throws and keeps the last', () async {
    final first = state();
    await write(_peer, first);
    // Where the next one would be written is taken.
    await file(_peer, 1).delete();
    await Directory(file(_peer, 1).path).create();

    await expectLater(
      write(_peer, state()),
      throwsA(isA<FileSystemException>()),
    );
    expect((await store.read(_peer))!.json, first.json);
  });

  test('clearing forgets every PC and the key', () async {
    await write(_peer, state());
    await write(_other, state());

    await store.clear();

    expect(directory.listSync(), isEmpty);
    expect(await const FlutterSecureStorage().readAll(), {'other': 'kept'});
  });

  test('nothing begun before a clear is written after it', () async {
    final since = store.cleared;
    final written = state();
    final clearing = FilePeerStore(() async => directory).clear();

    await expectLater(
      store.write(_peer, written, since: since),
      throwsA(isA<StateForgotten>()),
    );
    await clearing;
    expect(directory.listSync(), isEmpty);
  });
}
