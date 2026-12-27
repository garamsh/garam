import 'dart:convert';

import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/document.dart' show Purpose;
import 'package:garam_remote/src/send.dart' show sendDocument;
import 'package:test/test.dart';

import 'cast.dart';

void main() {
  test("what a phone approves is what the host's own rows give", () async {
    final cases = casesOf(vectors<Object>('send-approvals.json'));
    final approved = <SendButton>{};
    for (final one in cases) {
      final send = one['send']! as Json;
      // What a host is shown to refuse has buttons a viewer cannot name.
      final button = SendButton.values
          .where((button) => button.text == send['button'])
          .firstOrNull;
      if (button == null) continue;
      final document = sendDocument(
        account: send['account']! as String,
        button: button,
        card: send['card']! as String,
        device: Hash.read(send['device']),
        digest: send['digest']! as String,
        host: Hash.read(send['host']),
        value: Hash.read(send['value']),
      );
      expect(
        Purpose.send.hash([document]).text,
        one['challenge'],
        reason: '${one['name']}',
      );

      // The phone's own approval in the vectors, as Go signed it.
      if (one['refused'] != null) continue;
      final key = Device.of(one['device']).approvalKey!;
      if (key.algorithm != 'p256') continue;
      final given = (one['approval']! as Json)['signature'];
      expect(
        Signed(document, fromBase64(given)).isBy(key.key, Purpose.send),
        isTrue,
      );
      approved.add(button);
    }
    expect(approved, SendButton.values.toSet(), reason: 'both are there');
  });

  group('a send that the host gave', () {
    late Cast c;
    late DeviceList list;
    setUpAll(() async {
      c = await newCast();
      list = await listed(c.pc, [c.phone]);
    });
    final value = Hash.random();
    final data = <String, Object?>{
      'card': 'k1',
      'digest': 'd1',
      'value': value.text,
      'recipient': 'Ada',
      'text': 'Hello',
      'buttons': ['allow_once', 'reject_once'],
    };

    Future<Taken> opened(Word word, [EnvelopeClass? of]) async =>
        recipientOf(c.phone, list).open(
          await sealTo(
            headOf(c.pc, c.phone, list, of ?? EnvelopeClass.live),
            c.pc,
            c.phone,
            utf8.decode(word.bytes),
          ),
          now,
          stored,
        );
    Future<SendRequest> given([Json more = const {}]) async => SendRequest.of(
      await opened(
        Word(
          'send.value',
          answers: RandomId.random(),
          data: {...data, ...more},
        ),
      ),
    );

    test('is approved as it was shown', () async {
      final send = await given({
        'facts': [
          {'name': 'to', 'value': 'ada', 'of': 'allow_once'},
          {'name': 'by', 'value': 'mail'},
        ],
      });
      expect((send.recipient, send.text), ('Ada', 'Hello'));
      expect(send.facts, [
        (name: 'to', value: 'ada', of: 'allow_once'),
        (name: 'by', value: 'mail', of: null),
      ]);
      for (final button in SendButton.values) {
        final approval = send.approval(button);
        final signed = await approval.sign(c.phone.approval);
        expect(signed.value, value);
        final own = sendDocument(
          account: account,
          button: button,
          card: 'k1',
          device: c.phone.id,
          digest: 'd1',
          host: c.pc.id,
          value: value,
        );
        expect(approval.document, own);
        final point = c.phone.approval.publicKey;
        final by = Signed(own, signed.signature);
        expect(by.isBy(point, Purpose.send), isTrue);
        expect(by.isBy(point, Purpose.offer), isFalse);
      }
    });

    test('has no other button than it came with', () async {
      final send = await given({
        'buttons': ['reject_once', 'allow_always'],
      });
      expect(send.buttons, {SendButton.rejectOnce});
      send.approval(SendButton.rejectOnce);
      await expectThrows(
        Refusal.approval,
        () => send.approval(SendButton.allowOnce),
      );
    });

    test('says where it goes, or that this is not known', () async {
      Future<Space> space(Object? is_) async =>
          (await given({'recipientSpace': ?is_})).recipientSpace;
      expect(await space({'kind': 'personal'}), isA<PersonalSpace>());
      expect(
        await space({'kind': 'organization', 'name': 'Personal'}),
        isA<OrganizationSpace>().having((of) => of.name, 'name', 'Personal'),
      );
      expect(await space(null), isA<UnknownSpace>());
      expect(
        await space({'kind': 'team', 'name': 'Personal'}),
        isA<UnknownSpace>(),
      );
    });

    test('is made of nothing else that was opened', () async {
      final other = await opened(
        Word('refused', answers: RandomId.random(), data: {'reason': 'value'}),
      );
      await expectThrows(Refusal.word, () => SendRequest.of(other));
      final late = await opened(
        Word('send.value', answers: RandomId.random(), data: data),
        EnvelopeClass.latest,
      );
      expect(late.refused, Refusal.word);
      await expectThrows(Refusal.word, () => SendRequest.of(late));
    });
  });
}
