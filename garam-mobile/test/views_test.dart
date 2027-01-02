import 'dart:async';

import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/views.dart';
import 'package:garam_remote/garam_remote.dart' hide Space;

final _pc = Hash.read('A' * 43);
final _other = Hash.read('B' * 42 + 'A');

/// A view as the schema takes it: the word is written and read back, so a
/// test cannot hold what a PC cannot say.
Heard view(
  Hash from, {
  int number = 1,
  bool whole = true,
  int page = 1,
  int pages = 1,
  int at = 1000,
  int live = 1,
  Json more = const {},
}) {
  final word = Word(
    'view',
    data: {
      'number': number,
      'whole': whole,
      'page': page,
      'pages': pages,
      'at': at,
      ...more,
    },
  );
  final written = word.bytes;
  return (
    from: from,
    word: Word(
      'view',
      data: (jsonDecode(utf8.decode(written)) as Json)['data']! as Json,
    ),
    at: at,
    number: live,
    envelopeClass: EnvelopeClass.live,
  );
}

Json bot(String id, {String state = 'online', Json? space, String? look}) => {
  'id': id,
  'name': 'bot $id',
  'state': state,
  'space': ?space,
  'look': ?look,
};

Json chat(String id, {String bot = 'b', int? at = 100, bool? archived}) => {
  'id': id,
  'title': 'chat $id',
  'bots': [bot],
  'change': 1,
  'unread': 0,
  'archived': ?archived,
  if (at != null) 'last': {'text': 'last of $id', 'at': at},
};

Json entry(
  String id, {
  String kind = 'choose',
  String state = 'open',
  String? chat,
  int at = 50,
  Json? answer,
}) => {
  'id': id,
  'kind': kind,
  'bot': 'b',
  'chat': ?chat,
  'text': 'text of $id',
  'buttons': [
    {'const': '1', 'title': 'Yes'},
  ],
  'at': at,
  'state': state,
  'here': true,
  'answer': ?answer,
};

Json work(String id, {String state = 'running'}) => {
  'id': id,
  'bot': 'b',
  'state': state,
};

void main() {
  late HostViews views;
  late List<(Hash, String, Json)> said;
  var failing = false;

  setUp(() {
    said = [];
    failing = false;
    views = HostViews(
      approvalKey: (_, _) => throw StateError('no key'),
      write: (host, name, {data}) async => RandomId.random(),
      waiting: (host) async => [],
      say: (host, name, data, {id}) async {
        if (failing) throw const FormatException('not sent');
        said.add((host, name, data));
        return id ?? RandomId.random();
      },
    )..pcs({_pc: 'Studio'});
    views.presence(_pc, true);
    said.clear();
  });

  Future<List<ChatSummary>> rows() async =>
      (await views.watchChats().first as HostChats).chats;

  Future<HostHome> home() async => await views.watchHome().first as HostHome;

  test('a PC whose state is lost is held apart until heard again', () async {
    views.pcs({_pc: 'Studio'});
    views.heard(
      view(
        _pc,
        more: {
          'bots': [bot('b')],
          'chats': [chat('c')],
        },
      ),
    );

    views.lost(_pc);

    final lost = (await views.watchHome().first) as HostHome;
    expect(lost.lost, ['Studio']);
    expect(lost.pcs, isEmpty);
    expect(lost.missing, isEmpty);
    expect(lost.waiting, isNull);

    views.heard(view(_pc, number: 2, live: 2));

    expect(((await views.watchHome().first) as HostHome).lost, isEmpty);
  });

  test('a phone with no PC has no host', () async {
    views.pcs({});

    expect(await views.watchChats().first, isA<NoHost>());
    expect(await views.watchHome().first, isA<NoHomeHost>());
  });

  test(
    'a PC whose view has not come is missing, and nothing is counted',
    () async {
      expect((await home()).missing, ['Studio']);
      expect((await home()).waiting, isNull);
    },
  );

  test('the chats of one bot are told apart by their own names', () async {
    views.heard(
      view(
        _pc,
        more: {
          'bots': [bot('b'), bot('o')],
          'chats': [
            {...chat('c', at: 300), 'title': 'bot b'},
            chat('d', at: 200),
            chat('e', bot: 'o', at: 100),
          ],
        },
      ),
    );

    expect(
      [for (final row in await rows()) (row.botName, row.chatName)],
      [('bot b', null), ('bot b', 'chat d'), ('bot o', null)],
    );
  });

  test('a chat has its bot, its space and its last words', () async {
    views.heard(
      view(
        _pc,
        more: {
          'bots': [
            bot(
              'b',
              state: 'working',
              space: {'kind': 'organization', 'name': 'Acme'},
              look: '{"color":"teal","head":"cap","face":null,"tool":"new"}',
            ),
          ],
          'chats': [chat('c', at: 100), chat('d', at: 200)],
        },
      ),
    );

    final [first, second] = await rows();
    expect(first.id, '${_pc.text}/d');
    expect(second.botName, 'bot b');
    expect(second.state, BotState.working);
    expect((second.space as Organization).name, 'Acme');
    expect(second.look.color, BotColor.teal);
    expect(second.look.head, BotHeadwear.cap);
    expect(second.look.tool, isNull);
    expect(second.latest.text, 'last of c');
  });

  test('a space that is not said is not the owner\'s own', () async {
    views.heard(
      view(
        _pc,
        more: {
          'bots': [bot('b', look: 'not json')],
          'chats': [chat('c')],
        },
      ),
    );

    final [row] = await rows();
    expect(row.space, isA<SpaceNotKnown>());
    expect(row.look.color, BotColor.indigo);
  });

  test('a question that waits is what its chat shows', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('c', at: 10), chat('n', at: null)],
          'entries': [
            entry('1', chat: 'c', at: 40),
            entry('2', chat: 'c', at: 50),
            entry('3', chat: 'n', kind: 'task'),
            entry('4', chat: 'c', at: 60, state: 'answered'),
          ],
        },
      ),
    );

    final [row] = await rows();
    expect(row.latest, isA<OpenQuestion>());
    expect(row.latest.text, 'text of 2');
    expect(row.at!.millisecondsSinceEpoch, 50);
    expect(row.botName, 'chat c');
  });

  test('an archived chat has no row', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('c', archived: true)],
        },
      ),
    );

    expect(await rows(), isEmpty);
  });

  test('a bot of a PC that is away is off', () async {
    views.heard(
      view(
        _pc,
        more: {
          'bots': [bot('b', state: 'working')],
          'chats': [chat('c')],
        },
      ),
    );
    views.presence(_pc, false);

    expect((await rows()).single.state, BotState.off);
    expect((await home()).pcs.single.on, isFalse);
  });

  test(
    'home has what waits, the latest first, and the works in hand',
    () async {
      views.heard(
        view(
          _pc,
          more: {
            'entries': [
              entry('1', at: 10, chat: 'c'),
              entry('2', at: 20, state: 'withdrawn'),
              entry(
                '3',
                at: 30,
                state: 'answered',
                answer: {
                  'action': 'accept',
                  'pick': '1',
                  'at': 31,
                  'device': 'Mac',
                },
              ),
              entry('4', at: 5, kind: 'held'),
            ],
            'entriesTotal': 80,
            'works': [work('w'), work('x', state: 'done')],
          },
        ),
      );

      final pc = (await home()).pcs.single;
      expect(
        [for (final e in pc.entries) e.id.split('/').last],
        ['3', '1', '4'],
      );
      expect(pc.entries.first.answered!.said, 'Yes');
      expect(pc.entries.first.answered!.device, 'Mac');
      expect(pc.entries[1].chatId, '${_pc.text}/c');
      expect(pc.entries.last.kind, EntryKind.other);
      expect(pc.entriesTotal, 80);
      expect([for (final w in pc.works) w.id.split('/').last], ['w']);
      expect((await home()).waiting, 80);
    },
  );

  test('a view with a page missing deletes nothing', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('old')],
        },
      ),
    );

    views.heard(
      view(
        _pc,
        number: 2,
        pages: 2,
        more: {
          'chats': [chat('new', at: 200)],
        },
      ),
    );

    expect(await rows(), hasLength(2));
  });

  test('a whole view of all its pages leaves only what it gave', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('old')],
          'entries': [entry('1')],
        },
      ),
    );

    views.heard(
      view(
        _pc,
        number: 2,
        pages: 2,
        more: {
          'chats': [chat('a')],
        },
      ),
    );
    views.heard(
      view(
        _pc,
        number: 2,
        page: 2,
        pages: 2,
        more: {
          'chats': [chat('b', at: 200)],
        },
      ),
    );

    expect(
      [for (final row in await rows()) row.latest.text],
      ['last of b', 'last of a'],
    );
    expect((await home()).pcs.single.entries, isEmpty);
  });

  test('what changed replaces, and what is gone is deleted', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('c'), chat('d', at: 90)],
          'entries': [entry('1')],
          'works': [work('w')],
        },
      ),
    );

    views.heard(
      view(
        _pc,
        number: 2,
        whole: false,
        more: {
          'chats': [chat('c', at: 300)],
          'gone': [
            {'kind': 'chat', 'id': 'd'},
            {'kind': 'card', 'id': '1'},
            {'kind': 'work', 'id': 'w'},
            {'kind': 'new', 'id': 'c'},
          ],
        },
      ),
    );

    expect((await rows()).single.at!.millisecondsSinceEpoch, 300);
    final pc = (await home()).pcs.single;
    expect(pc.entries, isEmpty);
    expect(pc.works, isEmpty);
  });

  test('a view older than what is held changes nothing', () async {
    views.heard(view(_pc, number: 5, at: 2000));

    views.heard(
      view(
        _pc,
        number: 4,
        whole: false,
        at: 1500,
        more: {
          'chats': [chat('c')],
        },
      ),
    );

    expect(await rows(), isEmpty);
  });

  testWidgets('the lists are said to be on screen while they are watched', (
    tester,
  ) async {
    views.heard(view(_pc, number: 7));
    final listening = views.watchHome().listen((_) {});
    await tester.pump();
    expect(said.single.$2, 'view.open');
    expect(said.single.$3, {'after': 7});

    await tester.pump(const Duration(seconds: 30));
    expect(said, hasLength(2));

    // Its future does not complete on the test's clock.
    unawaited(listening.cancel());
    await tester.pump(const Duration(seconds: 90));
    expect(said, hasLength(2));
  });

  test('a new connection asks every PC for the whole', () {
    views.heard(view(_pc, number: 7));

    views.connected();

    expect(said.single.$2, 'view.get');
    expect(said.single.$3, isEmpty);
  });

  test('a PC that comes is asked', () {
    views.presence(_pc, false);
    said.clear();

    views.presence(_pc, true);
    views.presence(_pc, true);

    expect(said.single.$2, 'view.get');
  });

  test('a chat ends once what was held of it is dropped', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('c')],
        },
      ),
    );
    var ended = false;
    final listening = views
        .watchChat('${_pc.text}/c')
        .listen((_) {}, onDone: () => ended = true);
    await Future<void>.delayed(Duration.zero);
    expect(ended, isFalse);

    views.none();
    await Future<void>.delayed(Duration.zero);

    expect(ended, isTrue);
    await listening.cancel();
  });

  test('a PC no longer listed is dropped, and another is asked', () async {
    views.heard(
      view(
        _pc,
        more: {
          'chats': [chat('c')],
        },
      ),
    );

    views.pcs({_other: 'Laptop'});
    views.heard(view(_pc, number: 2));

    expect(await rows(), isEmpty);
    expect((await home()).missing, ['Laptop']);
    expect(said.first.$1, _other);
    expect(said.map((one) => one.$1), everyElement(_other));
  });

  testWidgets('a live number that was passed over asks for the whole, once', (
    tester,
  ) async {
    final listening = views.watchChats().listen((_) {});
    views.heard(view(_pc, live: 1));
    said.clear();

    // The next number is none passed over, and a kept word counts apart.
    views.heard(view(_pc, number: 2, whole: false, live: 2));
    final later = view(_pc, live: 40);
    views.heard((
      from: later.from,
      word: Word('ack'),
      at: later.at,
      number: later.number,
      envelopeClass: EnvelopeClass.kept,
    ));
    await tester.pump();
    expect(said, isEmpty);

    views.heard(view(_pc, number: 2, whole: false, live: 4));
    await tester.pump();
    expect(said.single.$2, 'view.get');
    expect(said.single.$3, isEmpty);

    // One answer makes good what is lost before it comes.
    views.heard(view(_pc, number: 3, whole: false, live: 7));
    await tester.pump(const Duration(seconds: 3));
    expect(said, hasLength(1));

    unawaited(listening.cancel());
    views.clear();
  });

  testWidgets('nothing is asked for the whole while no list is shown', (
    tester,
  ) async {
    views.heard(view(_pc, live: 1));
    said.clear();

    views.heard(view(_pc, number: 2, whole: false, live: 3));
    await tester.pump(const Duration(seconds: 3));
    expect(said, isEmpty);

    final listening = views.watchChats().listen((_) {});
    await tester.pump();
    expect([for (final one in said) one.$2], ['view.get', 'view.open']);

    unawaited(listening.cancel());
    views.clear();
  });

  testWidgets('a whole view that lost a page is asked again, 2 seconds on', (
    tester,
  ) async {
    final listening = views.watchChats().listen((_) {});
    views.heard(view(_pc, live: 1));
    said.clear();
    views.heard(view(_pc, number: 2, whole: false, live: 3));
    // The first page of the answer is lost.
    views.heard(view(_pc, number: 3, page: 2, pages: 3, live: 5));
    views.heard(view(_pc, number: 3, page: 3, pages: 3, live: 6));
    await tester.pump();
    expect(said, hasLength(1));

    await tester.pump(const Duration(seconds: 2));
    expect([for (final one in said) one.$2], ['view.get', 'view.get']);

    unawaited(listening.cancel());
    views.clear();
  });

  test('what could not be said stops nothing', () async {
    failing = true;

    views.connected();
    await Future<void>.delayed(Duration.zero);

    expect((await home()).missing, ['Studio']);
  });
}
