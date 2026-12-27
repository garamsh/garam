import 'dart:convert';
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
  AgreementKey keyOfDevice(DeviceList list, Hash id) {
    final device = list.device(id)!;
    final document = KeyDocument.read(device.keyDocument, account, device);
    return keyOf(
      document.keys.single.key,
      fromBase64((file['keys']! as Json)[id.text]),
    );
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
            return number == 1 ? keyOfDevice(devices, self) : null;
          },
          numbers: (_) =>
              Numbers(Marks(through: highest, live: highest, latest: highest)),
        );
        final reason = one['refused'];
        Taken? taken;
        final ofWord = reason == 'word' || reason == 'unknown_word';
        await expectRefused(
          ofWord ? null : reason,
          () async => taken = await recipient.open(
            Envelope.of(one['envelope']),
            one['now']! as int,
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
        await expectRefused(one['refused'], () {
          final ended = recipient.ended(
            Envelope.of(one['envelope']),
            one['now']! as int,
          );
          expect(ended.head.number, 1);
          numbers.apply(ended.change);
        });
        expect(numbers.marks.through, one['refused'] == null ? 1 : 0);
      });
    }
  });

  test('what is changed of an envelope is refused', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    for (final suite in c.pc.device.suites) {
      final head = headOf(
        c.phone,
        c.pc,
        devices,
        EnvelopeClass.live,
        suite: suite,
      );
      final sealed = await sealTo(head, c.phone, c.pc, _ask);
      final Envelope(head: document, :signature, :ciphertext!) = sealed;
      final pc = recipientOf(c.pc, devices);
      expect((await pc.open(sealed, now)).word.name, 'view.get');
      Future<void> refused(Refusal why, Envelope envelope) =>
          expectThrows(why, () => pc.open(envelope, now));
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
    }
  });

  test('a device that is not listed opens nothing', () async {
    final c = await newCast();
    final devices = await listed(c.pc, [c.phone]);
    final head = headOf(c.pc, c.laptop, devices, EnvelopeClass.kept);
    final sealed = await sealTo(head, c.pc, c.laptop, '{}');
    await expectThrows(
      Refusal.recipient,
      () => recipientOf(c.laptop, devices).open(sealed, now),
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
    final unknown = headOf(
      c.phone,
      c.pc,
      devices,
      EnvelopeClass.kept,
      suite: 3,
    );
    await expectThrows(Refusal.suite, () => sealed(word, under: unknown));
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
      ([2, 1], [1, 2], 2),
      ([9, 2], [9, 2], 2),
      ([1, 2], [2], 2),
    ]) {
      final chosen = keys(has).choose(wanting(wants));
      expect(chosen.suite, suite);
      expect(chosen.key.number, 4);
    }
    await expectThrows(Refusal.suite, () => keys([9]).choose(wanting([9])));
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

  // Between open and apply lies the caller's transaction.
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
    Future<Taken> open(Envelope envelope) async {
      final taken = await pc.open(envelope, now);
      numbers.apply(taken.change);
      return taken;
    }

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
      final taken = await pc.open(first, now);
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
      expectMarks(numbers.marks, {});
    }
    await open(first);
    final again = await open(first);
    expect(again.refused, Refusal.again);
    expect(() => again.word, throwsA(Refusal.again));

    // Another word under the number.
    final other = await sealed(kept, 1, text('erased', 9, 1, {'number': 0}));
    await expectThrows(Refusal.numberUsed, () => pc.open(other, now));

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
    await expectThrows(Refusal.seen, () => pc.open(seen, now));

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
}

const _ask =
    '{"word":"view.get","id":"AAAAAAAAAAAAAAAAAAAAAA","received":0,'
    '"oldest":1,"data":{}}';
