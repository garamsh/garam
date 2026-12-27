import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/views.dart';
import 'package:garam_remote/garam_remote.dart' hide Refusal, SendButton, Space;
import 'package:garam_remote/garam_remote.dart' as wire;
import 'package:garam_remote/src/boringssl.dart' show verifyP256;
import 'package:garam_remote/src/document.dart' show Purpose;
import 'package:garam_remote/src/send.dart' show sendDocument;

import 'host_world.dart';

final _value = Hash.read('A' * 43);
final _digest = 'C' * 43;

/// The phone's views and exchange, and the PC that answers them.
class _Phone {
  _Phone._(this.world);

  final HostWorld world;
  late final Exchange exchange;
  late final HostViews views;

  /// What the key's prompt does before it signs.
  Future<void> Function()? prompt;

  /// The PC's answers, by the name of the word they answer.
  final replies = <String, (String, Json)?>{};

  /// The words the PC read.
  final read = <Word>[];
  var signed = 0;

  /// The ID of the last word the phone said.
  late RandomId said;

  /// Set, the PC has answered before the phone learns what it said.
  var early = false;

  /// What the PC is doing, one word after another.
  Future<void> _pc = Future.value();

  static Future<_Phone> start() async {
    final world = HostWorld();
    await world.start();
    final phone = _Phone._(world);
    phone.exchange = world.exchange(
      onSend: (from, answers, request) =>
          phone.views.offered(from, answers, request),
    );
    phone.views = HostViews(
      say: (host, name, data) async {
        final id = await phone.exchange.say(host, name, data: data);
        phone.said = id;
        phone._pc = phone._pc.then((_) => phone._answer());
        if (phone.early) await phone._pc;
        return id;
      },
      write: (host, name, {data}) async => RandomId.random(),
      waiting: (host) async => [],
      approvalKey: () async {
        await phone.prompt?.call();
        phone.signed++;
        return world.phone.approval;
      },
    )..pcs({world.host: 'Studio'});
    phone.views.presence(world.host, true);
    phone.replies['send.open'] = ('send.value', phone.value());
    phone.replies['send.answer'] = (
      'send.result',
      {'entry': phone.card(state: 'answered')},
    );
    return phone;
  }

  String get held => '${world.host.text}/k';

  Json card({String state = 'open'}) => {
    'id': 'k',
    'kind': 'send',
    'bot': 'b',
    'text': 'to whom',
    'buttons': <Json>[],
    'digest': _digest,
    'at': 50,
    'state': state,
    'here': true,
  };

  Json value({
    List<String> buttons = const ['allow_once', 'reject_once'],
    Json? space,
    String card = 'k',
  }) => {
    'card': card,
    'digest': _digest,
    'value': _value.text,
    'recipient': '이지민',
    'recipientSpace': ?space,
    'text': '내일 보냅니다.',
    'buttons': buttons,
    'facts': [
      {'name': '첨부', 'value': '1개'},
    ],
  };

  Future<void> _answer() async {
    final given = [...world.posted];
    world.posted.clear();
    for (final one in given) {
      final Taken taken;
      try {
        taken = await world.open(one);
      } on wire.Refusal {
        // It is for another PC.
        continue;
      }
      read.add(taken.word);
      final reply = replies[taken.word.name];
      if (reply == null) continue;
      await hear(
        await world.from(
          reply.$1,
          data: reply.$2,
          answers: taken.id,
          envelopeClass: EnvelopeClass.live,
        ),
      );
    }
  }

  Future<void> hear(Envelope envelope) async {
    final heard = await exchange.take(envelope);
    if (heard != null) views.heard(heard);
  }

  /// What the PC read of approving a send.
  List<String> get asked => [
    for (final one in read)
      if (one.name.startsWith('send.')) one.name,
  ];

  Word word(String name) => read.singleWhere((one) => one.name == name);
}

Matcher _refused([Object reason = Refusal.unavailable]) => throwsA(
  isA<HostRefusal>().having((refusal) => refusal.reason, 'reason', reason),
);

void main() {
  late _Phone phone;

  setUp(() async => phone = await _Phone.start());
  tearDown(() => phone.views.clear());

  test('the whole is shown as the PC gave it', () async {
    final value = await phone.views.openSend(phone.held);

    expect(phone.word('send.open').data, {'card': 'k'});
    expect(value.cardId, phone.held);
    expect(value.recipient, '이지민');
    expect(value.text, '내일 보냅니다.');
    expect(value.facts.single.name, '첨부');
    expect(value.buttons, [SendButton.allowOnce, SendButton.rejectOnce]);
    expect(value.recipientSpace, isA<SpaceNotKnown>());
  });

  test('an answer that outruns the word it answers is taken', () async {
    phone.early = true;

    final value = await phone.views.openSend(phone.held);

    expect(value.text, '내일 보냅니다.');
  });

  test('a space the PC names is its own', () async {
    phone.replies['send.open'] = (
      'send.value',
      phone.value(space: {'kind': 'organization', 'name': '가람'}),
    );

    final value = await phone.views.openSend(phone.held);

    expect((value.recipientSpace as Organization).name, '가람');
  });

  test('a press is signed by the approval key, over what was shown', () async {
    final value = await phone.views.openSend(phone.held);

    await phone.views.answerSend(value, SendButton.rejectOnce);

    final data = phone.word('send.answer').data!;
    expect(data['card'], 'k');
    expect(data['digest'], _digest);
    expect(data['button'], 'reject_once');
    expect(data['value'], _value.text);
    final document = sendDocument(
      account: account,
      button: wire.SendButton.rejectOnce,
      card: 'k',
      device: phone.world.phone.device.id,
      digest: _digest,
      host: phone.world.host,
      value: _value,
    );
    expect(
      verifyP256(
        phone.world.phone.approval.publicKey,
        Purpose.send.input([document]),
        fromBase64((data['approval']! as Json)['signature']! as String),
      ),
      isTrue,
    );
  });

  test('a value is answered once', () async {
    final value = await phone.views.openSend(phone.held);
    await phone.views.answerSend(value, SendButton.allowOnce);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce),
      _refused(),
    );
    expect(phone.signed, 1);
  });

  test('only what was last read of a card is answered', () async {
    final old = await phone.views.openSend(phone.held);
    await phone.views.openSend(phone.held);

    await expectLater(
      phone.views.answerSend(old, SendButton.allowOnce),
      _refused(),
    );
    expect(phone.signed, 0);
  });

  test('a button the PC did not name is not signed', () async {
    phone.replies['send.open'] = (
      'send.value',
      phone.value(buttons: ['reject_once']),
    );
    final value = await phone.views.openSend(phone.held);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce),
      _refused(),
    );
    expect(phone.signed, 0);
  });

  test('turning back at the prompt sends nothing and spends nothing', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => throw const KeyRefused(KeyRefusal.cancelled);

    await phone.views.answerSend(value, SendButton.allowOnce);

    expect(phone.asked, ['send.open']);
    phone.prompt = null;
    await phone.views.answerSend(value, SendButton.allowOnce);
    expect(phone.word('send.answer').data!['button'], 'allow_once');
  });

  test('a locked key is not taken for turning back', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => throw const KeyRefused(KeyRefusal.locked);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce),
      throwsA(isA<KeyRefused>()),
    );
  });

  test('a phone forgotten at the prompt sends nothing', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => phone.views.clear();

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce),
      _refused(),
    );
    expect(phone.asked, ['send.open']);
  });

  test('the PC can ask to be answered on its own screen', () async {
    phone.replies['send.open'] = ('refused', {'reason': 'answer_on_host'});

    await expectLater(
      phone.views.openSend(phone.held),
      _refused(Refusal.answerOnHost),
    );
  });

  test('a refused answer fails', () async {
    final value = await phone.views.openSend(phone.held);
    phone.replies['send.answer'] = ('refused', {'reason': 'too_late'});

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce),
      _refused(),
    );
  });

  test('the whole of another card is not shown', () async {
    phone.replies['send.open'] = ('send.value', phone.value(card: 'other'));

    await expectLater(phone.views.openSend(phone.held), _refused());
  });

  test('a PC that is off is not asked', () async {
    phone.views.presence(phone.world.host, false);

    await expectLater(phone.views.openSend(phone.held), _refused());
    expect(phone.asked, isEmpty);
  });

  test('a PC taken off the list ends what waits for it', () async {
    phone.replies['send.open'] = null;
    final asked = phone.views.openSend(phone.held);
    final failed = expectLater(asked, _refused());
    await pumpEventQueue();

    phone.views.pcs({});

    // Ahead of the time an answer is waited for.
    await failed.timeout(const Duration(seconds: 1));
  });

  test('another PC cannot answer for the one that was asked', () async {
    final other = await phone.world.addPc();
    phone.views.pcs({phone.world.host: 'Studio', other: 'Laptop'});
    phone.replies['send.open'] = null;
    final asked = phone.views.openSend(phone.held);
    var ended = false;
    unawaited(
      asked.then((_) {}, onError: (Object _) {}).then((_) => ended = true),
    );
    await pumpEventQueue();

    phone.views.heard((
      from: other,
      word: Word(
        'refused',
        data: {'reason': 'unavailable'},
        answers: phone.said,
      ),
      at: wall,
      number: 1,
      envelopeClass: EnvelopeClass.live,
    ));
    await pumpEventQueue();

    expect(ended, isFalse);
  });

  test('the card stands as the PC answered it', () async {
    await phone.hear(
      await phone.world.from(
        'view',
        data: {
          'number': 1,
          'whole': true,
          'page': 1,
          'pages': 1,
          'at': 1000,
          'entries': [phone.card()],
        },
        envelopeClass: EnvelopeClass.live,
      ),
    );
    Home? shown;
    final listening = phone.views.watchHome().listen((home) => shown = home);
    addTearDown(listening.cancel);
    final value = await phone.views.openSend(phone.held);

    await phone.views.answerSend(value, SendButton.allowOnce);
    await pumpEventQueue();

    final entry = (shown! as HostHome).pcs.single.entries.single;
    expect(entry.answered, isNotNull);
  });
}
