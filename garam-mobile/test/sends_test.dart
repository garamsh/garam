import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/views.dart';
import 'package:garam_remote/garam_remote.dart' hide Refusal, SendButton, Space;
import 'package:garam_remote/garam_remote.dart' as wire;

import 'host_world.dart';

bool _stands() => true;

/// The 64 bytes of r and s in a DER signature.
List<int> _sideBySide(Uint8List der) {
  List<int> number(int at) {
    final bytes = der.sublist(at + 2, at + 2 + der[at + 1]);
    return [
      ...List.filled(bytes.length < 32 ? 32 - bytes.length : 0, 0),
      ...bytes.skip(bytes.length > 32 ? bytes.length - 32 : 0),
    ];
  }

  return [...number(2), ...number(4 + der[3])];
}

/// A key that keeps what it signed and what it answered.
class _Recorded implements wire.SigningKey {
  _Recorded(this._key);

  final wire.SigningKey _key;
  Uint8List? message;
  Uint8List? signature;

  @override
  Uint8List get publicKey => _key.publicKey;

  @override
  Future<Uint8List> sign(Uint8List message) async {
    this.message = message;
    return signature = await _key.sign(message);
  }
}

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

  /// The last whole of a message that a PC gave.
  SendRequest? given;

  /// The words the PC read.
  final read = <Word>[];
  var signed = 0;
  _Recorded? key;

  /// The ID of the last word the phone said.
  late RandomId said;

  /// Set, what is said from now on fails as it goes out.
  var lost = false;

  /// The other PCs that answer too.
  final others = <Hash>[];

  /// Where each word the PCs read went.
  final went = <(Hash, Word)>[];

  /// Set, the PC has answered before the phone learns what it said.
  var early = false;

  /// What the PC is doing, one word after another.
  Future<void> _pc = Future.value();

  static Future<_Phone> start() async {
    final world = HostWorld();
    await world.start();
    final phone = _Phone._(world);
    phone.exchange = world.exchange(
      onSend: (from, answers, request) {
        phone.given = request;
        phone.views.offered(from, answers, request);
      },
    );
    phone.views = HostViews(
      say: (host, name, data, {id}) async {
        if (phone.lost) throw StateError('no network');
        final sent = await phone.exchange.say(host, name, data: data, id: id);
        phone.said = sent;
        phone._pc = phone._pc.then((_) => phone._answer());
        if (phone.early) await phone._pc;
        return sent;
      },
      write: (host, name, {data}) async => RandomId.random(),
      waiting: (host) async => [],
      approvalKey: (recipient, button) async {
        phone.named.add(recipient);
        phone.pressed.add(button);
        await phone.prompt?.call();
        phone.signed++;
        return phone.key = _Recorded(world.phone.approval);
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
    String? card,
  }) => {
    'card': ?card,
    'digest': _digest,
    'value': _value.text,
    'recipient': '이지민',
    'recipientSpace': ?space,
    'text': '내일 보냅니다.',
    'buttons': buttons,
    'facts': [
      {'name': 'due', 'value': '1월 3일'},
    ],
  };

  Future<void> _answer() async {
    final given = [...world.posted];
    world.posted.clear();
    for (final one in given) {
      for (final by in [null, ...others]) {
        final Taken taken;
        try {
          taken = await world.open(one, by: by);
        } on wire.Refusal {
          // It is for another PC.
          continue;
        }
        read.add(taken.word);
        went.add((by ?? world.host, taken.word));
        final reply = replies[taken.word.name];
        if (reply == null) break;
        await hear(
          await world.from(
            reply.$1,
            data: reply.$1 == 'send.value'
                ? {'card': taken.word.data!['card'], ...reply.$2}
                : reply.$2,
            answers: taken.id,
            envelopeClass: EnvelopeClass.live,
            by: by,
          ),
        );
        break;
      }
    }
  }

  Future<void> hear(Envelope envelope) async {
    final heard = await exchange.take(envelope);
    if (heard != null) views.heard(heard);
  }

  /// Who each prompt for the key named.
  final pressed = <SendButton>[];
  final named = <String>[];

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
    expect(value.facts.single.name, 'due');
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

    await phone.views.answerSend(value, SendButton.rejectOnce, stands: _stands);

    expect(phone.named, ['이지민']);
    final data = phone.word('send.answer').data!;
    expect(data['card'], 'k');
    expect(data['digest'], _digest);
    expect(data['button'], 'reject_once');
    expect(data['value'], _value.text);
    // What the key was asked to sign, under the label of a send.
    final document = jsonEncode({
      'account': account,
      'button': 'reject_once',
      'card': 'k',
      'device': phone.world.phone.device.id.text,
      'digest': _digest,
      'host': phone.world.host.text,
      'v': 1,
      'value': _value.text,
    });
    expect(
      utf8.decode(phone.key!.message!),
      'remote-devices/v1/send-approval\u0000$document',
    );
    // The key answers in DER, and garam takes r and s side by side.
    expect(
      fromBase64((data['approval']! as Json)['signature']! as String),
      _sideBySide(phone.key!.signature!),
    );
  });

  test('a value is answered once', () async {
    final value = await phone.views.openSend(phone.held);
    await phone.views.answerSend(value, SendButton.allowOnce, stands: _stands);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
      _refused(),
    );
    expect(phone.signed, 1);
  });

  test('only what was last read of a card is answered', () async {
    final old = await phone.views.openSend(phone.held);
    await phone.views.openSend(phone.held);

    await expectLater(
      phone.views.answerSend(old, SendButton.allowOnce, stands: _stands),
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
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
      _refused(),
    );
    expect(phone.signed, 0);
  });

  test('turning back at the prompt sends nothing and spends nothing', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => throw const KeyRefused(KeyRefusal.cancelled);

    await phone.views.answerSend(value, SendButton.allowOnce, stands: _stands);

    expect(phone.asked, ['send.open']);
    phone.prompt = null;
    await phone.views.answerSend(value, SendButton.allowOnce, stands: _stands);
    expect(phone.word('send.answer').data!['button'], 'allow_once');
  });

  test('a locked key is not taken for turning back', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => throw const KeyRefused(KeyRefusal.locked);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
      throwsA(isA<KeyRefused>()),
    );
  });

  test('a phone forgotten at the prompt sends nothing', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => phone.views.clear();

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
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

  test('a PC that says nothing went fails the answer', () async {
    for (final reason in ['changed', 'value', 'approval', 'too_late']) {
      final value = await phone.views.openSend(phone.held);
      phone.replies['send.answer'] = ('refused', {'reason': reason});

      await expectLater(
        phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
        _refused(),
      );
    }
  });

  test('a PC that cannot say what came of it is not taken for no', () async {
    final value = await phone.views.openSend(phone.held);
    phone.replies['send.answer'] = ('refused', {'reason': 'unavailable'});

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
      _refused(Refusal.unknown),
    );
  });

  test('an answer that fails on its way out may have gone', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => phone.lost = true;

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
      _refused(Refusal.unknown),
    );
  });

  test('a PC taken off the list may have acted on an answer', () async {
    final value = await phone.views.openSend(phone.held);
    phone.replies['send.answer'] = null;
    final answered = phone.views.answerSend(
      value,
      SendButton.allowOnce,
      stands: _stands,
    );
    final failed = expectLater(answered, _refused(Refusal.unknown));
    await pumpEventQueue();

    phone.views.pcs({});

    await failed.timeout(const Duration(seconds: 1));
  });

  testWidgets('an answer is waited for longer than a PC takes to send', (
    tester,
  ) async {
    await tester.runAsync(() => phone.views.openSend(phone.held));
    // Views of their own, whose words no exchange has to carry: the
    // clock of this test drives their timers alone.
    final said = <RandomId>[];
    final views = HostViews(
      say: (host, name, data, {id}) async {
        final sent = id ?? RandomId.random();
        said.add(sent);
        return sent;
      },
      write: (host, name, {data}) async => RandomId.random(),
      waiting: (host) async => [],
      approvalKey: (_, _) async => phone.world.phone.approval,
    )..pcs({phone.world.host: 'Studio'});
    views.presence(phone.world.host, true);
    SendValue? value;
    unawaited(views.openSend(phone.held).then((read) => value = read));
    await tester.pump();
    views.offered(phone.world.host, said.last, phone.given!);
    await tester.pump();

    Object? failed;
    unawaited(
      views
          .answerSend(value!, SendButton.allowOnce, stands: _stands)
          .then((_) {}, onError: (Object error) => failed = error),
    );
    await tester.pump(const Duration(seconds: 31));
    expect(failed, isNull);
    await tester.pump(const Duration(seconds: 30));

    expect((failed! as HostRefusal).reason, Refusal.unknown);
    // What still runs by the clock ends with the views.
    views.clear();
  });

  test('what no longer stands once signed is not given', () async {
    final value = await phone.views.openSend(phone.held);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: () => false),
      _refused(),
    );
    expect(phone.signed, 1);
    expect(phone.asked, ['send.open']);
  });

  test('a PC that goes off at the prompt is given nothing', () async {
    final value = await phone.views.openSend(phone.held);
    phone.prompt = () async => phone.views.presence(phone.world.host, false);

    await expectLater(
      phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
      _refused(),
    );
    expect(phone.asked, ['send.open']);
  });

  test('two cards of two PCs are each answered to their own', () async {
    final other = await phone.world.addPc();
    phone.others.add(other);
    phone.views.pcs({phone.world.host: 'Studio', other: 'Laptop'});
    phone.views.presence(other, true);

    final shown = await Future.wait([
      phone.views.openSend(phone.held),
      phone.views.openSend('${phone.world.host.text}/j'),
      phone.views.openSend('${other.text}/k'),
    ]);
    await Future.wait([
      for (final value in shown)
        phone.views.answerSend(value, SendButton.allowOnce, stands: _stands),
    ]);

    expect(
      {
        for (final (to, word) in phone.went)
          if (word.name == 'send.answer') (to, word.data!['card']),
      },
      {(phone.world.host, 'k'), (phone.world.host, 'j'), (other, 'k')},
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

    await phone.views.answerSend(value, SendButton.allowOnce, stands: _stands);
    await pumpEventQueue();

    final entry = (shown! as HostHome).pcs.single.entries.single;
    expect(entry.answered, isNotNull);
  });
}
