import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/peer_state.dart';
import 'package:garam_mobile/host/link/views.dart';
import 'package:garam_remote/garam_remote.dart' hide Space;

final _pc = Hash.read('A' * 43);
final _cardId = '${_pc.text}/k';
final _digest = 'A' * 43;

Heard heard(String name, Json data, {RandomId? answers}) => (
  from: _pc,
  word: Word(name, data: data, answers: answers),
  at: 1000,
  number: 1,
  envelopeClass: name == 'receipt' ? EnvelopeClass.kept : EnvelopeClass.live,
);

Json card({String state = 'open'}) => {
  'id': 'k',
  'kind': 'choose',
  'bot': 'b',
  'text': 'which?',
  'buttons': [
    {'const': '1', 'title': 'Yes'},
  ],
  'digest': _digest,
  'at': 50,
  'state': state,
  'here': true,
};

void main() {
  late HostViews views;
  late List<(String, Json, RandomId)> written;
  late List<Waiting> waiting;
  late Home shown;
  var tried = true;

  setUp(() {
    written = [];
    waiting = [];
    tried = true;
    views = HostViews(
      approvalKey: (_, _) => throw StateError('no key'),
      say: (host, name, data, {id}) async => id ?? RandomId.random(),
      write: (host, name, {data}) async {
        final id = RandomId.random();
        written.add((name, data!, id));
        waiting.add(
          Waiting(
            number: written.length,
            id: id,
            name: name,
            data: data,
            tried: tried,
          ),
        );
        return id;
      },
      waiting: (host) async => waiting,
    )..pcs({_pc: 'Studio'});
    views.presence(_pc, true);
    views.heard(
      heard('view', {
        'number': 1,
        'whole': true,
        'page': 1,
        'pages': 1,
        'at': 1000,
        'entries': [card()],
      }),
    );
    final listening = views.watchHome().listen((home) => shown = home);
    addTearDown(listening.cancel);
  });

  tearDown(() => views.clear());

  PcView pc() => (shown as HostHome).pcs.single;

  Future<void> answer() async {
    await views.answer(_cardId, _digest, '1');
    await pumpEventQueue();
  }

  Future<void> receipt(String outcome, RandomId of, {Json? entry}) async {
    views.heard(
      heard('receipt', {
        'outcome': outcome,
        'reason': ?outcome == 'refused' ? 'too_late' : null,
        'entry': ?entry,
      }, answers: of),
    );
    await pumpEventQueue();
  }

  Future<void> away() async {
    views.presence(_pc, false);
    await pumpEventQueue();
  }

  test('an answer is written with what was shown', () async {
    await answer();

    expect(written.single.$1, 'card.answer');
    expect(written.single.$2, {
      'card': 'k',
      'digest': _digest,
      'action': 'accept',
      'pick': '1',
    });
    expect(pc().pending[_cardId]!.pick, '1');
    expect(pc().pending[_cardId]!.waiting, isFalse);
  });

  test('a second press while one has no receipt writes nothing', () async {
    await answer();
    await answer();

    expect(written, hasLength(1));
  });

  test('an answer for a PC that is off waits, where garam has it', () async {
    await answer();

    await away();

    expect(pc().pending[_cardId]!.waiting, isTrue);
  });

  test('an answer garam was not given does not wait', () async {
    tried = false;
    await answer();

    await away();

    expect(pc().pending[_cardId]!.waiting, isFalse);
  });

  test('the receipt ends the answer and gives the card as it stands', () async {
    await answer();

    await receipt(
      'received',
      written.single.$3,
      entry: card(state: 'answered'),
    );

    expect(pc().pending, isEmpty);
    expect(pc().entries.single.answered, isNotNull);
  });

  test('an answer whose time ran out is no longer pending', () async {
    await answer();

    views.ended(_pc, waiting.single);
    await pumpEventQueue();

    expect(pc().pending, isEmpty);
  });

  test('an answer is taken back only once the PC says so', () async {
    await answer();
    final sent = written.single.$3;
    await away();

    await views.takeBackAnswer(_cardId);
    await pumpEventQueue();

    expect(written.last.$1, 'chat.take_back');
    expect(written.last.$2, {'sent': sent.text});
    expect(pc().pending, hasLength(1));

    await receipt('taken_back', written.last.$3);
    expect(pc().pending, isEmpty);
  });

  test('an answer that was begun is not dropped by a late take back', () async {
    await answer();
    await views.takeBackAnswer(_cardId);

    await receipt('refused', written.last.$3);

    expect(pc().pending, hasLength(1));
  });

  test('an answer that waited before the app started is shown', () async {
    await away();
    waiting.add(
      Waiting(
        number: 1,
        id: RandomId.random(),
        name: 'card.answer',
        data: {'card': 'k', 'digest': _digest, 'action': 'accept', 'pick': '1'},
        tried: true,
      ),
    );

    views.presence(_pc, true);
    await pumpEventQueue();

    expect(pc().pending[_cardId]!.pick, '1');
  });
}
