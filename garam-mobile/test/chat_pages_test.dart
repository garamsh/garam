import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/views.dart';
import 'package:garam_remote/garam_remote.dart' hide Space;

final _pc = Hash.read('A' * 43);
final _chatId = '${_pc.text}/c';

/// A word as a phone reads it from its bytes.
Heard heard(String name, Json data, {int live = 1, RandomId? answers}) {
  final written = Word(name, data: data, answers: answers).bytes;
  final read = jsonDecode(utf8.decode(written)) as Json;
  return (
    from: _pc,
    word: Word(name, data: read['data']! as Json, answers: answers),
    at: 1000,
    number: live,
    envelopeClass: EnvelopeClass.live,
  );
}

Json message(
  String id,
  int place, {
  int? change,
  String from = 'b',
  String? state,
  int? textBytes,
}) => {
  'id': id,
  'place': place,
  'change': change ?? place,
  'from': from,
  'at': 100 + place,
  'text': 'text of $id',
  'state': ?state,
  'textBytes': ?textBytes,
};

Heard page(
  List<Json> items, {
  RandomId? answers,
  int change = 10,
  bool more = false,
  List<String>? gone,
  int live = 1,
}) => heard(
  'chat.page',
  {'chat': 'c', 'change': change, 'items': items, 'more': more, 'gone': ?gone},
  answers: answers,
  live: live,
);

void main() {
  late HostViews views;
  late List<(String, Json, RandomId)> said;
  late List<Chat> shown;
  late StreamSubscription<Chat> watching;

  setUp(() {
    said = [];
    shown = [];
    views = HostViews(
      approvalKey: () => throw StateError('no key'),
      write: (host, name, {data}) async => RandomId.random(),
      waiting: (host) async => [],
      say: (host, name, data) async {
        final id = RandomId.random();
        said.add((name, data, id));
        return id;
      },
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
            'unread': 0,
          },
        ],
      }),
    );
    said.clear();
  });

  tearDown(() => views.clear());

  Future<void> watch() async {
    watching = views.watchChat(_chatId).listen(shown.add);
    addTearDown(watching.cancel);
    await pumpEventQueue();
  }

  List<String> gets() => [
    for (final (name, data, _) in said)
      if (name == 'chat.get') '${data['after']}',
  ];

  RandomId lastGet() => said.lastWhere((one) => one.$1 == 'chat.get').$3;

  Future<void> answer(Heard Function(RandomId) with_) async {
    views.heard(with_(lastGet()));
    await pumpEventQueue();
  }

  List<String> texts() => [
    for (final entry in shown.last.entries)
      switch (entry) {
        OwnerWords(:final text) => 'me: $text',
        BotReply(:final text) => text,
        StaysOnHost() => 'stays',
      },
  ];

  test(
    'a chat is asked for as it is watched, and shown once it came',
    () async {
      await watch();

      expect([for (final one in said) one.$1], ['chat.get', 'chat.open']);
      expect(shown, isEmpty);

      await answer(
        (id) => page([
          message('two', 2),
          message('one', 1, from: 'owner'),
          {'place': 3, 'change': 3, 'line': 'stays_on_host'},
        ], answers: id),
      );

      expect(shown.last.botName, 'Bori');
      expect(shown.last.pc, 'Studio');
      expect(shown.last.pcOn, isTrue);
      expect(texts(), ['me: text of one', 'text of two', 'stays']);
    },
  );

  test('a change takes an older one\'s place and what is gone goes', () async {
    await watch();
    await answer(
      (id) => page([
        message('one', 1, from: 'owner'),
        message('two', 2, change: 5),
      ], answers: id),
    );

    views.heard(
      page([
        message('one', 1, from: 'owner', change: 11, state: 'taken_back'),
        {...message('two', 2, change: 4), 'text': 'older'},
      ], change: 11),
    );
    await pumpEventQueue();
    expect(texts(), ['me: text of one', 'text of two']);
    expect(
      (shown.last.entries.first as OwnerWords).delivery,
      Delivery.takenBack,
    );

    views.heard(page([], change: 12, gone: ['one']));
    await pumpEventQueue();
    expect(texts(), ['text of two']);
  });

  test('a text that was cut shows that it goes on', () async {
    await watch();
    await answer(
      (id) => page([message('one', 1, textBytes: 99999)], answers: id),
    );

    expect(texts(), ['text of one…']);
  });

  test('a chat opened again asks what changed, page by page', () async {
    await watch();
    await answer(
      (id) => page([message('one', 1)], answers: id, change: 3, more: true),
    );
    // More of a latest page is what came before it.
    expect(gets(), ['null']);
    await watching.cancel();
    said.clear();

    await watch();
    expect(gets(), ['3']);
    await answer(
      (id) => page(
        [message('two', 2, change: 5)],
        answers: id,
        change: 9,
        more: true,
      ),
    );
    expect(gets(), ['3', '5']);

    // A change sent meanwhile does not move past what is still to come.
    views.heard(page([message('nine', 9, change: 9)], change: 9));
    await pumpEventQueue();
    await watching.cancel();
    said.clear();
    await watch();
    expect(gets(), ['5']);
    await answer(
      (id) => page([message('three', 3, change: 7)], answers: id, change: 9),
    );
    expect(texts(), [
      'text of one',
      'text of two',
      'text of three',
      'text of nine',
    ]);
    await watching.cancel();
    said.clear();
    await watch();
    expect(gets(), ['9']);
  });

  test(
    'a change sent before the latest page is not where it is held',
    () async {
      await watch();
      views.heard(page([message('nine', 9)], change: 9));
      await pumpEventQueue();
      await watching.cancel();
      said.clear();

      await watch();

      expect(gets(), ['null']);
    },
  );

  test('a lost live word asks a watched chat what changed', () async {
    await watch();
    await answer(
      (id) => page([message('one', 1)], answers: id, change: 3, live: 2),
    );
    said.clear();

    views.heard(page([message('two', 2)], change: 4, live: 4));
    await pumpEventQueue();

    // Asked before the page that showed the gap moved what is held.
    expect(gets(), ['3']);
  });

  test('a PC that is off shows its chat with nothing in it', () async {
    views.presence(_pc, false);

    await watch();

    expect(shown.single.pcOn, isFalse);
    expect(shown.single.entries, isEmpty);
    expect(shown.single.state, BotState.off);
  });

  testWidgets('a chat on the screen is said to be, every 30 seconds', (
    tester,
  ) async {
    final listening = views.watchChat(_chatId).listen((_) {});
    await tester.pump(const Duration(seconds: 61));

    final names = [for (final one in said) one.$1];
    expect(names.where((name) => name == 'chat.open'), hasLength(3));
    // No page came, so the latest is asked for again each time.
    expect(names.where((name) => name == 'chat.get'), hasLength(3));

    unawaited(listening.cancel());
    said.clear();
    await tester.pump(const Duration(seconds: 31));
    expect(said, isEmpty);
  });
}
