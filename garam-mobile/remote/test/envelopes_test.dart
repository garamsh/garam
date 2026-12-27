import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:garam_remote/garam_remote.dart';
import 'package:test/test.dart';

import 'bytes.dart';
import 'cast.dart';

void main() {
  final file = vectors<Json>('envelopes.json');
  DeviceList list() => DeviceList.read(
    file['account']! as String,
    signedOf(file['entries']),
    [Signed.of(file['leaving'])],
  );
  // The public half stands in the device's own key document.
  AgreementKey? keyOfDevice(DeviceList list, Hash id, int number) {
    final device = list.device(id)!;
    final document = KeyDocument.read(device.keyDocument, account, device);
    final key = document.keys
        .where((key) => key.number == number && key.suites.contains(1))
        .firstOrNull;
    if (key == null) return null;
    final secrets = (file['keys']! as Json)[id.text]! as Json;
    return keyOf(key.key, fromBase64(secrets['$number']));
  }

  // A phone has no suite 2: an envelope by it is refused as such, where
  // nothing that is looked at before refuses it.
  Object? expectedOf(Json one) {
    const before = [
      'size',
      'form',
      'recipient',
      'sender',
      'role',
      'signature',
      'list_unknown',
    ];
    final envelope = Envelope.of(one['envelope']);
    final head = jsonDecode(utf8.decode(envelope.head)) as Json;
    final reason = one['refused'];
    return head['suite'] == 2 && !before.contains(reason) ? 'suite' : reason;
  }

  group('an envelope', () {
    for (final one in casesOf(file['cases'])) {
      test(one['name'], () async {
        final devices = list();
        final self = Hash.read(one['to']);
        final highest = one['highest'] as int? ?? 0;
        var asked = false;
        final recipient = Recipient(
          account: account,
          self: self,
          list: devices,
          key: (number, _) {
            asked = true;
            return keyOfDevice(devices, self, number);
          },
          numbers: (_) =>
              Numbers(Marks(through: highest, live: highest, latest: highest)),
        );
        final reason = expectedOf(one);
        Taken? taken;
        final ofWord = reason == 'word' || reason == 'unknown_word';
        await expectRefused(
          ofWord ? null : reason,
          () async => taken = await recipient.open(
            Envelope.of(one['envelope']),
            one['now']! as int,
            stored,
          ),
        );
        if (reason != 'ended') {
          expect(
            asked,
            reason == null || reason == 'key' || reason == 'open' || ofWord,
            reason: 'whether the key was asked for',
          );
        }
        if (taken == null) return;
        final Taken(:head, :change) = taken!;
        final marks = change.marks;
        expect(head.number, switch (head.envelopeClass!) {
          EnvelopeClass.kept => marks.through,
          EnvelopeClass.live => marks.live,
          EnvelopeClass.latest => marks.latest,
        }, reason: 'the number is used, also where the word is refused');
        await expectRefused(reason, () => taken!.word);
        if (reason != null) return;
        expect(head.to, self);
        expect(taken!.id, taken!.word.id);
        expect(
          jsonDecode(utf8.decode(taken!.word.bytes)),
          jsonDecode(one['word']! as String),
        );
      });
    }
  });

  group('a head alone', () {
    for (final one in casesOf(file['ended'])) {
      test(one['name'], () async {
        final numbers = Numbers(const Marks(known: 1));
        final recipient = Recipient(
          account: account,
          self: Hash.read(one['to']),
          list: list(),
          key: (_, _) => throw StateError('a head alone needs no key'),
          numbers: (_) => numbers,
        );
        final reason = expectedOf(one);
        await expectRefused(reason, () async {
          final head = await recipient.ended(
            Envelope.of(one['envelope']),
            one['now']! as int,
            (_, change) async {
              expect(change.marks.through, 1);
              expect(numbers.marks.through, 0, reason: 'stored first');
            },
          );
          expect(head.number, 1);
        });
        expect(numbers.marks.through, reason == null ? 1 : 0);
      });
    }
  });

  test('what is changed of an envelope is refused', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    final head = headOf(c.phone, c.pc, devices, EnvelopeClass.live);
    final sealed = await sealTo(head, c.phone, c.pc, _ask);
    final Envelope(head: document, :signature, :ciphertext!) = sealed;
    final pc = recipientOf(c.pc, devices);
    expect((await pc.open(sealed, now, stored)).word.name, 'view.get');
    Future<void> refused(Refusal why, Envelope envelope) =>
        expectThrows(why, () => pc.open(envelope, now, stored));
    await refused(
      Refusal.signature,
      Envelope(
        head: document,
        signature: turned(signature, 3),
        ciphertext: ciphertext,
      ),
    );
    await refused(
      Refusal.ciphertext,
      Envelope(
        head: document,
        signature: signature,
        ciphertext: turned(ciphertext, ciphertext.length - 1),
      ),
    );
    final toPhone = await seal(
      head,
      utf8.encode(_ask),
      c.phone.receiving.publicKey,
      c.phone.identity,
    );
    await refused(Refusal.open, toPhone);
  });

  test('a device that is not listed opens nothing', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    final head = headOf(c.pc, c.laptop, devices, EnvelopeClass.kept);
    final sealed = await sealTo(head, c.pc, c.laptop, '{}');
    await expectThrows(
      Refusal.recipient,
      () => recipientOf(c.laptop, devices).open(sealed, now, stored),
    );
  });

  test('what is not sealed', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    final head = headOf(c.phone, c.pc, devices, EnvelopeClass.kept);
    final key = c.pc.receiving.publicKey;
    Future<Envelope> sealed(Uint8List word, {Uint8List? to, Head? under}) =>
        seal(under ?? head, word, to ?? key, c.phone.identity);
    final word = utf8.encode(_ask);
    final most = await sealed(Uint8List(maxWord));
    expect(most.ciphertext, hasLength(64 * 1024 + 16));
    await expectThrows(Refusal.size, () => sealed(Uint8List(maxWord + 1)));
    await expectThrows(Refusal.key, () => sealed(word, to: Uint8List(32)));
    await expectThrows(Refusal.key, () => sealed(word, to: key.sublist(0, 31)));
    for (final suite in [2, 3]) {
      final other = headOf(
        c.phone,
        c.pc,
        devices,
        EnvelopeClass.kept,
        suite: suite,
      );
      await expectThrows(Refusal.suite, () => sealed(word, under: other));
    }
  });

  test("the recipient's first suite is taken", () async {
    final c = await newCast();
    KeyDocument keys(List<int> suites) => KeyDocument(
      account: account,
      at: now,
      device: c.pc.id,
      keys: [ReceivingKey(key: Uint8List(32), number: 4, suites: suites)],
      sequence: 1,
    );
    Device wanting(List<int> suites) => Device(
      approvalKey: c.pc.device.approvalKey,
      identityKey: c.pc.device.identityKey,
      keyDocument: c.pc.device.keyDocument,
      kind: Kind.pc,
      name: 'PC',
      role: Role.both,
      suites: suites,
    );
    for (final (wants, has, suite) in [
      ([1, 2], [1, 2], 1),
      ([2, 1], [1, 2], 1),
      ([9, 1], [9, 1], 1),
    ]) {
      final chosen = keys(has).choose(wanting(wants));
      expect(chosen.suite, suite);
      expect(chosen.key.number, 4);
    }
    for (final suites in [
      [2],
      [9],
    ]) {
      await expectThrows(
        Refusal.suite,
        () => keys(suites).choose(wanting(suites)),
      );
    }
  });

  test('the time of the next envelope', () {
    for (final (last, at, again) in [
      (now - 1, now, false),
      (now, now + 1, false),
      (now + 5 * minute, now + 5 * minute + 1, false),
      (now + 5 * minute + 1, now, true),
      (now + 365 * day, now, true),
      (0, now, false),
    ]) {
      expect(nextAt(last, now), (at: at, again: again), reason: '$last');
    }
  });

  test('an envelope is kept while the key does not serve', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    final numbers = Numbers();
    final sealed = await sealTo(
      headOf(c.phone, c.pc, devices, EnvelopeClass.kept),
      c.phone,
      c.pc,
      jsonEncode({'data': <String, Object?>{}, 'name': 'x'}),
    );
    final locked = Recipient(
      account: account,
      self: c.pc.id,
      list: devices,
      key: (_, _) => _Locked(c.pc.receiving),
      numbers: (_) => numbers,
    );
    var stores = 0;
    await expectLater(
      locked.open(sealed, now, (_) async => stores++),
      throwsA(isA<_LockedKey>()),
    );
    // Nothing was stored or numbered, so it opens once the key serves.
    expect(stores, 0);
    expect(numbers.marks.json, const Marks().json);
  });

  test('what is stored with a word', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    final numbers = Numbers();
    final pc = recipientOf(c.pc, devices, numbers);
    Future<Envelope> sealed(EnvelopeClass of, int number, String text) =>
        sealTo(
          headOf(c.phone, c.pc, devices, of, number: number),
          c.phone,
          c.pc,
          text,
        );
    String text(String name, int received, int oldest, Json data) =>
        utf8.decode(
          Word(name, data: data, received: received, oldest: oldest).bytes,
        );
    Future<Taken> open(Envelope envelope) => pc.open(envelope, now, stored);

    const kept = EnvelopeClass.kept, live = EnvelopeClass.live;
    void expectMarks(Marks marks, Json is_) =>
        expect(marks.json, {...const Marks().json, ...is_});

    final write = text('chat.write', 4, 1, {
      'bot': 'b1',
      'text': 'Hi',
      'writtenAt': now,
    });
    final first = await sealed(kept, 1, write);
    // A transaction that failed: nothing was taken.
    for (var i = 0; i < 2; i++) {
      final failed = pc.open(first, now, (taken) async {
        expect(taken.refused, isNull);
        expectMarks(taken.change.marks, {
          'through': 1,
          'known': 1,
          'received': 4,
        });
        expect(
          [for (final row in taken.change.put) row.json],
          [Row(1, id: taken.id, until: taken.head.until).json],
        );
        throw const FileSystemException('the disk is full');
      });
      await expectLater(failed, throwsA(isA<FileSystemException>()));
      expectMarks(numbers.marks, {});
    }
    await open(first);
    final again = await open(first);
    expect(again.refused, Refusal.again);
    expect(() => again.word, throwsA(Refusal.again));

    // Another word under the number.
    final other = await sealed(kept, 1, text('erased', 9, 1, {'number': 0}));
    await expectThrows(Refusal.numberUsed, () => open(other));

    // The same word under another number is refused and uses it.
    final moved = await open(await sealed(kept, 2, write));
    expect(moved.refused, Refusal.idUsed);
    expect(numbers.marks.through, 2);

    // A word that is refused still has its ID for the receipt.
    final erased = text('erased', 0, 1, {'number': 0});
    final broken = erased.replaceFirst('"received":0', '"received":-1');
    final refused = await open(await sealed(kept, 3, broken));
    expect(refused.refused, Refusal.word);
    expect(refused.id, isNotNull);
    expect((await open(await sealed(kept, 4, '{"id":3}'))).id, isNull);
    expect(numbers.marks.through, 4);

    // A live word carries both numbers of the kept ones too.
    await open(await sealed(live, 3, text('view.get', 7, 8, {})));
    final marks = {'through': 7, 'known': 7, 'live': 3, 'received': 7};
    expectMarks(numbers.marks, marks);
    await open(await sealed(live, 4, text('view.get', 2, 3, {})));
    expectMarks(numbers.marks, {...marks, 'live': 4});
    final seen = await sealed(live, 4, text('view.get', 2, 3, {}));
    await expectThrows(Refusal.seen, () => open(seen));

    // So does one whose name nobody knows.
    final unknown = text('view.get', 9, 10, {}).replaceFirst('view.get', 'x');
    final taken = await open(await sealed(live, 5, unknown));
    expect(taken.refused, Refusal.unknownWord);
    expectMarks(numbers.marks, {
      'through': 9,
      'known': 9,
      'live': 5,
      'received': 9,
    });
  });

  group('envelopes of one sender that come at once', () {
    late Cast c;
    late DeviceList devices;
    late Numbers numbers;
    late Recipient pc;
    setUp(() async {
      c = await newCast();
      devices = await listed(c.pc, [c.phone, c.browser]);
      numbers = Numbers();
      final ofBrowser = Numbers();
      pc = Recipient(
        account: account,
        self: c.pc.id,
        list: devices,
        key: (_, _) => c.pc.receiving,
        numbers: (from) => from == c.phone.id ? numbers : ofBrowser,
      );
    });
    Future<Envelope> sealed(EnvelopeClass of, int number, {Actor? from}) {
      final by = from ?? c.phone;
      final word = of == EnvelopeClass.kept
          ? Word('chat.take_back', data: {'sent': RandomId.random().text})
          : Word('view.get', data: {});
      final head = headOf(by, c.pc, devices, of, number: number);
      return sealTo(head, by, c.pc, utf8.decode(word.bytes));
    }

    const kept = EnvelopeClass.kept, live = EnvelopeClass.live;

    test('the same one is taken once', () async {
      final one = await sealed(kept, 1);
      final both = await Future.wait([
        pc.open(one, now, stored),
        pc.open(one, now, stored),
      ]);
      expect([for (final taken in both) taken.refused], [null, Refusal.again]);
      final other = await sealed(live, 1);
      final first = pc.open(other, now, stored);
      await expectThrows(Refusal.seen, () => pc.open(other, now, stored));
      expect((await first).refused, isNull);
    });

    test('the next waits until the one before is stored', () async {
      final five = await sealed(live, 5), six = await sealed(live, 6);
      final storing = Completer<void>(), stores = Completer<void>();
      final begun = <int>[];
      final first = pc.open(five, now, (taken) {
        begun.add(taken.head.number);
        storing.complete();
        return stores.future;
      });
      final second = pc.open(six, now, (taken) async {
        begun.add(taken.head.number);
        expect(numbers.marks.live, 5);
      });
      await storing.future;
      // Another sender's do not wait.
      await pc.open(await sealed(live, 1, from: c.browser), now, stored);
      expect(begun, [5]);
      stores.complete();
      await Future.wait([first, second]);
      expect(begun, [5, 6]);
      expect(numbers.marks.live, 6);
    });

    test('a later one that came first leaves the earlier one out', () async {
      final five = await sealed(live, 5), six = await sealed(live, 6);
      final first = pc.open(six, now, stored);
      await expectThrows(Refusal.seen, () => pc.open(five, now, stored));
      await first;
      expect(numbers.marks.live, 6);
    });

    test('one that is not stored holds up nothing', () async {
      final one = await sealed(kept, 1);
      final failed = pc.open(one, now, (_) => throw StateError('no disk'));
      final next = pc.open(one, now, stored);
      await expectLater(failed, throwsStateError);
      expect((await next).refused, isNull);
      expect(numbers.marks.through, 1);
    });

    test('one whose sender was removed meanwhile is not taken', () async {
      final five = await sealed(live, 5), six = await sealed(live, 6);
      final first = pc.open(five, now, (_) async {
        devices.take(
          await devices.signRemove(c.phone.id, now, c.pc.id, c.pc.approval),
        );
      });
      final second = expectThrows(
        Refusal.sender,
        () => pc.open(six, now, (_) => fail('it is stored')),
      );
      await first;
      await second;
    });
  });
}

const _ask =
    '{"word":"view.get","id":"AAAAAAAAAAAAAAAAAAAAAA","received":0,'
    '"oldest":1,"data":{}}';

final class _LockedKey implements Exception {}

final class _Locked implements AgreementKey {
  _Locked(this._key);

  final AgreementKey _key;

  @override
  Uint8List get publicKey => _key.publicKey;

  @override
  Future<Uint8List?> agree(Uint8List peer) => throw _LockedKey();
}
