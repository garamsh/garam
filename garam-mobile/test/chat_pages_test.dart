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

  /// What happens while a word is still being said.
  void Function(String name, RandomId id)? early;

  setUp(() {
    said = [];
    shown = [];
    early = null;
    views = HostViews(
      approvalKey: (_, _) => throw StateError('no key'),
      write: (host, name, {data}) async => RandomId.random(),
      waiting: (host) async => [],
      say: (host, name, data, {id}) async {
        final sent = id ?? RandomId.random();
        said.add((name, data, sent));
        early?.call(name, sent);
        return sent;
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
        AutomationBegan() => 'automation',
        CardLine() => 'card',
        SendLine() => 'send waits',
        WorkLine(:final state, :final steps) => 'work ${state.name} $steps',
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

  test('a send that waits is a line under its item until it no longer '
      'does', () async {
    await watch();
    await answer(
      (id) => page([
        {
          ...message('one', 1),
          'sendWaits': true,
          'work': {'id': 'w', 'bot': 'b', 'state': 'running', 'steps': 2},
        },
        {...message('two', 2), 'sendWaits': false},
      ], answers: id),
    );

    expect(texts(), [
      'text of one',
      'work running 2',
      'send waits',
      'text of two',
    ]);

    views.heard(page([message('one', 1, change: 11)], change: 11));
    await pumpEventQueue();

    expect(texts(), ['text of one', 'text of two']);
  });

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

  test('a page of only what is gone is read on from its change', () async {
    await watch();
    await answer(
      (id) => page([
        message('one', 1, from: 'owner'),
        message('two', 2),
      ], answers: id),
    );
    await watching.cancel();
    said.clear();
    await watch();

    await answer(
      (id) => page([], change: 14, gone: ['one'], more: true, answers: id),
    );

    final next = said.lastWhere((word) => word.$1 == 'chat.get');
    expect(next.$2['after'], 14);
    expect(texts(), ['text of two']);
  });

  test('an answer that comes before its word was said is taken', () async {
    early = (name, id) {
      if (name == 'chat.get') {
        views.heard(page([message('one', 1)], answers: id, more: true));
      }
    };

    await watch();

    expect(texts(), ['text of one']);
    expect(shown.last.older, More.there);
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
        // Of a page with more after it, the last change it brought.
        change: 5,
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

  group('what is before the latest page', () {
    Future<void> latest({bool more = true}) async {
      await watch();
      await answer(
        (id) => page(
          [message('eight', 8), message('nine', 9)],
          answers: id,
          change: 9,
          more: more,
        ),
      );
    }

    test('is asked for from the oldest held, and goes above', () async {
      await latest();
      expect(shown.last.older, More.there);
      said.clear();

      await views.loadOlder(_chatId);
      await pumpEventQueue();

      expect(said.single.$2, {'chat': 'c', 'before': 8});
      expect(shown.last.older, More.loading);
      await answer(
        (id) => page([message('six', 6), message('seven', 7)], answers: id),
      );
      expect(shown.last.older, More.none);
      expect(texts(), [
        'text of six',
        'text of seven',
        'text of eight',
        'text of nine',
      ]);
    });

    test('leaves where the chat is held as it was', () async {
      await latest();
      await views.loadOlder(_chatId);
      await answer(
        (id) =>
            page([message('seven', 7)], answers: id, change: 99, more: true),
      );
      expect(shown.last.older, More.there);
      await watching.cancel();
      said.clear();

      await watch();

      expect(gets(), ['9']);
    });

    test('is asked for once at a time', () async {
      await latest();
      said.clear();

      await views.loadOlder(_chatId);
      await views.loadOlder(_chatId);

      expect(said, hasLength(1));
    });

    test('shows no item with others missing below it', () async {
      await latest();

      views.heard(page([message('two', 2, change: 11)], change: 11));
      await pumpEventQueue();

      expect(texts(), ['text of eight', 'text of nine']);
    });

    test('is not asked for where the first page holds all', () async {
      await latest(more: false);
      said.clear();

      await views.loadOlder(_chatId);

      expect(shown.last.older, More.none);
      expect(said, isEmpty);
    });

    testWidgets('that does not come can be asked for again', (tester) async {
      final listening = views.watchChat(_chatId).listen(shown.add);
      await tester.pump();
      views.heard(
        page([message('eight', 8)], answers: lastGet(), change: 8, more: true),
      );
      await tester.pump();
      await views.loadOlder(_chatId);
      await tester.pump(const Duration(seconds: 11));
      expect(shown.last.older, More.failed);
      said.clear();

      await views.loadOlder(_chatId);

      expect(said.single.$1, 'chat.get');
      unawaited(listening.cancel());
      views.clear();
    });
  });

  group('a cut text', () {
    // "text of one" is 11 bytes, and each of these 3 more.
    Json part(int from, String text) => {
      'chat': 'c',
      'message': 'one',
      'from': from,
      'text': text,
      'textBytes': 17,
    };

    Future<void> cut() async {
      await watch();
      await answer(
        (id) => page([message('one', 1, textBytes: 17)], answers: id),
      );
      said.clear();
    }

    More rest() => (shown.last.entries.single as BotReply).rest;

    Future<void> hear(Json data) async {
      views.heard(heard('message.part', data, answers: RandomId.random()));
      await pumpEventQueue();
    }

    test('is read on by bytes until it is whole', () async {
      await cut();

      await views.loadRest(_chatId, 'one');
      await pumpEventQueue();
      expect(rest(), More.loading);
      expect(said.single.$2, {'chat': 'c', 'message': 'one', 'from': 11});
      await hear(part(11, '가'));
      expect(said.last.$2['from'], 14);
      expect(texts(), ['text of one가…']);
      await hear(part(14, '나'));

      expect(texts(), ['text of one가나']);
      expect(rest(), More.none);
      expect(said, hasLength(2));
    });

    test('takes no part that does not go on from its end', () async {
      await cut();
      await views.loadRest(_chatId, 'one');

      await hear(part(14, '나'));

      expect(texts(), ['text of one…']);
    });

    test('that changed is read from its new text', () async {
      await cut();
      await views.loadRest(_chatId, 'one');
      await hear(part(11, '가'));

      views.heard(
        page([
          {...message('one', 1, change: 11, textBytes: 40), 'text': 'new'},
        ], change: 11),
      );
      await pumpEventQueue();

      expect(texts(), ['new…']);
      expect(rest(), More.there);
    });

    testWidgets('a part that does not come fails, and can be asked again', (
      tester,
    ) async {
      final listening = views.watchChat(_chatId).listen(shown.add);
      await tester.pump();
      views.heard(page([message('one', 1, textBytes: 17)], answers: lastGet()));
      await tester.pump();
      await views.loadRest(_chatId, 'one');
      await tester.pump(const Duration(seconds: 11));
      expect(rest(), More.failed);
      said.clear();

      await views.loadRest(_chatId, 'one');

      expect(said.single.$1, 'message.get');
      unawaited(listening.cancel());
      views.clear();
    });
  });

  Json worked(String state, {int? steps, int change = 1}) => {
    ...message('one', 1, change: change, from: 'owner'),
    'work': {
      'id': 'one',
      'bot': 'b',
      'state': state,
      'steps': ?steps,
      'startedAt': 100,
    },
  };

  Json step(String id, String state, {String? title}) => {
    'id': id,
    'state': state,
    'startedAt': 100,
    'title': title ?? 'step $id',
  };

  group('a work', () {
    late List<List<String>> told;

    RandomId lastSteps() => said.lastWhere((one) => one.$1 == 'steps.get').$3;

    List<Object?> asked() => [
      for (final (name, data, _) in said)
        if (name == 'steps.get') data['after'],
    ];

    Future<void> hearSteps(
      int number,
      List<Json> steps, {
      RandomId? answers,
      bool more = false,
    }) async {
      views.heard(
        heard('steps', {
          'work': 'one',
          'number': number,
          'steps': steps,
          'more': more,
        }, answers: answers ?? lastSteps()),
      );
      await pumpEventQueue();
    }

    Future<void> follow(String state) async {
      await watch();
      await answer((id) => page([worked(state, steps: 2)], answers: id));
      told = [];
      final steps = views
          .watchSteps(_chatId, 'one')
          .listen(
            (all) => told.add([
              for (final one in all) '${one.title} ${one.state.name}',
            ]),
          );
      addTearDown(steps.cancel);
      await pumpEventQueue();
    }

    test('is a line under the words it was done for', () async {
      await watch();
      await answer((id) => page([worked('done', steps: 2)], answers: id));

      expect(texts(), ['me: text of one', 'work done 2']);
    });

    test('that ended without a step is not told', () async {
      await watch();
      await answer((id) => page([worked('done')], answers: id));

      expect(texts(), ['me: text of one']);
    });

    test('in hand is told before its first step', () async {
      await watch();
      await answer((id) => page([worked('running')], answers: id));

      expect(texts(), ['me: text of one', 'work running 0']);
    });

    test('has its steps put together from what changed', () async {
      await follow('running');
      expect(asked(), [null]);

      await hearSteps(5, [step('a', 'running')]);
      expect(told.last, ['step a running']);
    });

    test('is asked for the rest at once where there is more', () async {
      await follow('running');

      await hearSteps(5, [step('a', 'done')], more: true);

      expect(asked(), [null, 5]);
      expect(told, isEmpty);
      await hearSteps(6, [step('b', 'running')]);
      expect(told.last, ['step a done', 'step b running']);
    });

    test('has the time of a step only once it ended', () async {
      await watch();
      await answer((id) => page([worked('running', steps: 2)], answers: id));
      final told = <List<Duration?>>[];
      final steps = views
          .watchSteps(_chatId, 'one')
          .listen((all) => told.add([for (final one in all) one.lasted]));
      addTearDown(steps.cancel);
      await pumpEventQueue();

      await hearSteps(5, [
        {...step('a', 'done'), 'endedAt': 2100},
        step('b', 'running'),
      ]);

      expect(told.last, [const Duration(seconds: 2), null]);
    });

    test('reads a state it does not know as running', () async {
      await follow('running');

      await hearSteps(5, [step('a', 'paused')]);

      expect(told.last, ['step a running']);
    });

    test('takes the answer to its latest request alone', () async {
      await follow('running');

      await hearSteps(5, [step('a', 'done')], answers: RandomId.random());

      expect(told, isEmpty);
    });

    testWidgets('is asked again while it is shown, until it ended', (
      tester,
    ) async {
      final listening = views.watchChat(_chatId).listen(shown.add);
      await tester.pump();
      views.heard(page([worked('running', steps: 1)], answers: lastGet()));
      await tester.pump();
      final steps = views.watchSteps(_chatId, 'one').listen((_) {});
      await tester.pump();
      views.heard(
        heard('steps', {
          'work': 'one',
          'number': 5,
          'steps': [step('a', 'running')],
          'more': false,
        }, answers: lastSteps()),
      );
      await tester.pump(const Duration(seconds: 2));
      expect(asked(), [null, 5]);

      views.heard(
        page([worked('done', steps: 1, change: 11)], change: 11, live: 2),
      );
      await tester.pump(const Duration(seconds: 6));
      expect(asked(), [null, 5]);

      unawaited(steps.cancel());
      unawaited(listening.cancel());
      views.clear();
    });

    test('is not asked of a PC that is off', () async {
      await watch();
      await answer((id) => page([worked('done', steps: 2)], answers: id));
      views.presence(_pc, false);

      final steps = views.watchSteps(_chatId, 'one').listen((_) {});
      addTearDown(steps.cancel);
      await pumpEventQueue();

      expect(asked(), isEmpty);
    });
  });
}
