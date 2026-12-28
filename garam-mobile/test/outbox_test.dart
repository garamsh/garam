import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/peer_state.dart';
import 'package:garam_mobile/host/link/views.dart';
import 'package:garam_remote/garam_remote.dart' hide Space;

final _pc = Hash.read('A' * 43);
final _chatId = '${_pc.text}/c';

Heard heard(String name, Json data, {RandomId? answers}) => (
  from: _pc,
  word: Word(name, data: data, answers: answers),
  at: 1000,
  number: 1,
  envelopeClass: name == 'receipt' ? EnvelopeClass.kept : EnvelopeClass.live,
);

void main() {
  late HostViews views;
  late List<(String, Json, RandomId)> written;
  late List<Waiting> waiting;
  late List<Chat> shown;
  RandomId? asked;
  var tried = true;
  var failing = false;

  setUp(() {
    written = [];
    waiting = [];
    shown = [];
    tried = true;
    failing = false;
    views = HostViews(
      approvalKey: (_, _) => throw StateError('no key'),
      say: (host, name, data, {id}) async {
        final said = id ?? RandomId.random();
        if (name == 'chat.get') asked = said;
        return said;
      },
      write: (host, name, {data}) async {
        if (failing) throw const FormatException('too long');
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
      now: () => DateTime.fromMillisecondsSinceEpoch(5000),
    )..pcs({_pc: 'Studio'});
    views.presence(_pc, true);
    views.heard(
      heard('view', {
        'number': 1,
        'whole': true,
        'page': 1,
        'pages': 1,
        'at': 1000,
        'bots': [
          {'id': 'b', 'name': 'Bori', 'state': 'online'},
        ],
        'chats': [
          {
            'id': 'c',
            'title': 'a chat',
            'bots': ['b'],
            'change': 1,
          },
        ],
      }),
    );
  });

  tearDown(() => views.clear());

  Future<void> watch() async {
    final listening = views.watchChat(_chatId).listen(shown.add);
    addTearDown(listening.cancel);
    await pumpEventQueue();
  }

  /// The latest page, which the chat waits for.
  Future<void> paged([List<Json> items = const []]) async {
    views.heard(
      heard('chat.page', {
        'chat': 'c',
        'change': 1,
        'items': items,
        'more': false,
      }, answers: asked),
    );
    await pumpEventQueue();
  }

  List<String> words() => [
    for (final entry in shown.last.entries)
      if (entry case OwnerWords(:final text, :final delivery))
        '$text ${delivery.name}',
  ];

  Future<void> receipt(String outcome, RandomId of) async {
    views.heard(heard('receipt', {'outcome': outcome}, answers: of));
    await pumpEventQueue();
  }

  Future<void> send(String text) async {
    await views.send(_chatId, text);
    await pumpEventQueue();
  }

  Future<void> away() async {
    views.presence(_pc, false);
    await pumpEventQueue();
  }

  /// A chat shows before its page only while its PC is off.
  Future<void> open() async {
    await away();
    await watch();
    views.presence(_pc, true);
    await pumpEventQueue();
    await paged();
  }

  test('words are written to their chat and shown as they go', () async {
    await open();

    await send('hello');

    expect(written.single.$1, 'chat.write');
    expect(written.single.$2, {
      'chat': 'c',
      'text': 'hello',
      'writtenAt': 5000,
    });
    expect(words(), ['hello sending']);

    await away();
    expect(words(), ['hello held']);
  });

  test('words garam was not given are not held', () async {
    tried = false;
    await open();
    await send('hello');

    await away();

    expect(words(), ['hello sending']);
  });

  test('the receipt says what became of words', () async {
    await open();
    await send('one');
    await send('two');
    await send('three');

    await receipt('received', written[0].$3);
    await receipt('taken_back', written[1].$3);
    await receipt('refused', written[2].$3);

    expect(words(), ['one received', 'two takenBack', 'three notDelivered']);
  });

  test('words whose time ran out are not delivered', () async {
    await open();
    await send('hello');

    views.ended(_pc, waiting.single);
    await pumpEventQueue();

    expect(words(), ['hello notDelivered']);
  });

  test('words among the items are shown once, as the item', () async {
    await open();
    await send('hello');

    await paged([
      {
        'id': 'm',
        'place': 1,
        'change': 1,
        'from': 'owner',
        'at': 100,
        'text': 'hello',
        'sentId': written.single.$3.text,
      },
    ]);

    expect(words(), ['hello received']);
  });

  test('taking words back asks the PC, and only its answer says so', () async {
    await open();
    await send('hello');
    final id = written.single.$3;

    await views.takeBack(_chatId, id.text);
    await pumpEventQueue();

    expect(written.last.$1, 'chat.take_back');
    expect(written.last.$2, {'sent': id.text});
    expect(words(), ['hello sending']);

    await receipt('taken_back', written.last.$3);
    expect(words(), ['hello takenBack']);
  });

  test('words that were begun are not shown as taken back', () async {
    await open();
    await send('hello');
    await receipt('received', written.single.$3);
    await views.takeBack(_chatId, written.first.$3.text);

    await receipt('refused', written.last.$3);

    expect(words(), ['hello received']);
  });

  test('sending again writes the words once more in their place', () async {
    await open();
    await send('hello');
    await receipt('refused', written.single.$3);
    waiting.clear();

    await views.sendAgain(_chatId, written.single.$3.text);
    await pumpEventQueue();

    expect(written, hasLength(2));
    expect(words(), ['hello sending']);
  });

  test('words the phone could not take are not shown', () async {
    await open();
    failing = true;

    await expectLater(views.send(_chatId, 'hello'), throwsFormatException);
    await pumpEventQueue();

    expect(words(), isEmpty);
  });

  test('words that waited before the app started are shown', () async {
    await away();
    waiting.add(
      Waiting(
        number: 1,
        id: RandomId.random(),
        name: 'chat.write',
        data: {'chat': 'c', 'text': 'from before', 'writtenAt': 1},
        tried: true,
      ),
    );

    await watch();

    expect(words(), ['from before held']);
  });
}
