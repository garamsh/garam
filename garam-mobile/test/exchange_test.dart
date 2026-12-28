import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_mobile/host/link/peer_state.dart';
import 'package:garam_remote/garam_remote.dart';

import 'host_world.dart';

Json _write([String text = '안녕']) => {
  'chat': 'c1',
  'text': text,
  'writtenAt': wall,
};

Json _entry(HostWorld world) => {'entry': world.list.newest.text};

void main() {
  late HostWorld world;
  late Exchange exchange;

  setUp(() async {
    await (world = HostWorld()).start();
    exchange = world.exchange();
  });

  Future<List<String>> names() async => [
    for (final taken in await world.heard()) taken.word.name,
  ];

  test('a written word reaches the PC under its ID', () async {
    final id = await exchange.write(world.host, 'chat.write', data: _write());

    final taken = (await world.heard()).single;
    expect(taken.word.id, id);
    expect(taken.word.data!['text'], '안녕');
    expect(taken.head.number, 1);
  });

  test('a word is kept before it is given to garam', () async {
    var kept = -1;
    world.posting = () => kept =
        (world.store.kept[world.host]!['waiting']! as List<Object?>).length;

    await exchange.write(world.host, 'chat.write', data: _write());

    expect(kept, 1);
  });

  test('a word waits until the PC has a receipt for it', () async {
    final id = await exchange.write(world.host, 'chat.write', data: _write());

    expect(await exchange.waiting(world.host), hasLength(1));
    final heard = await exchange.take(
      await world.from('receipt', data: {'outcome': 'done'}, answers: id),
    );

    expect(heard!.word.name, 'receipt');
    expect(await exchange.waiting(world.host), isEmpty);
  });

  test('a word the PC says it has is kept no longer', () async {
    await exchange.write(world.host, 'chat.write', data: _write('하나'));
    await exchange.write(world.host, 'chat.write', data: _write('둘'));

    await exchange.take(
      await world.from('list.confirmed', data: _entry(world), received: 1),
    );

    expect((await exchange.waiting(world.host)).single.number, 2);
  });

  test('a word is given once on a connection and again on the next', () async {
    final id = await exchange.write(world.host, 'chat.write', data: _write());
    await exchange.flush(world.host);
    final first = (await world.heard()).single;

    await exchange.reconnected();
    await exchange.flush(world.host);

    // The PC has the first: the same number and ID come again.
    final again = (await world.heard()).single;
    expect((again.head.number, again.id), (first.head.number, id));
  });

  test(
    'a word garam did not take is given later, and none before it',
    () async {
      world.down = true;
      await exchange.write(world.host, 'chat.write', data: _write('하나'));
      await exchange.write(world.host, 'chat.write', data: _write('둘'));
      expect(world.posted, isEmpty);
      world.down = false;

      await exchange.flush(world.host);

      final taken = await world.heard();
      expect([for (final one in taken) one.word.data!['text']], ['하나', '둘']);
    },
  );

  test('a number is not given twice after a restart', () async {
    await exchange.write(world.host, 'chat.write', data: _write());
    await exchange.say(world.host, 'view.open', data: {});

    final later = world.exchange();
    await later.write(world.host, 'chat.write', data: _write());
    await later.say(world.host, 'view.open', data: {});

    expect(world.store.kept[world.host]!['next'], {'kept': 3, 'live': 3});
  });

  test('a kept word of the PC is acted on once and acked each time', () async {
    final envelope = await world.from('list.confirmed', data: _entry(world));

    final first = await exchange.take(envelope);
    expect(first!.from, world.host);
    expect(await names(), ['ack']);
    expect(await exchange.confirmed(world.host), [world.list.newest]);

    expect(await world.exchange().take(envelope), isNull);
    expect(await names(), ['ack']);
  });

  test('a live word of the PC is taken once', () async {
    final envelope = await world.from(
      'view',
      data: {'number': 1, 'whole': false, 'page': 1, 'pages': 1, 'at': wall},
      envelopeClass: EnvelopeClass.live,
    );

    expect((await exchange.take(envelope))!.word.name, 'view');
    await expectLater(world.exchange().take(envelope), throwsA(Refusal.seen));
  });

  test('a number that did not come is asked for', () async {
    await exchange.take(
      await world.from('list.confirmed', data: _entry(world), number: 3),
    );

    final taken = await world.heard();
    final resend = taken.firstWhere((one) => one.word.name == 'resend');
    expect(resend.word.data!['numbers'], [1, 2]);
  });

  test('what the PC asks for is given again', () async {
    await exchange.write(world.host, 'chat.write', data: _write());
    world.posted.clear();

    await exchange.take(
      await world.from(
        'resend',
        data: {
          'numbers': [1],
        },
        envelopeClass: EnvelopeClass.live,
      ),
    );

    expect((await world.open(world.posted.single)).head.number, 1);
  });

  test('a newer key of the PC is sealed to', () async {
    await exchange.write(world.host, 'chat.write', data: _write());
    world.posted.clear();
    final newer = LockableKey();
    world.keys[3] = newer;
    final document = await world.pc.keyDocument(2, [(3, newer)], world.host);

    await exchange.take(
      await world.from(
        'resend',
        data: {
          'numbers': [1],
          'keyDocument': document.json,
        },
        envelopeClass: EnvelopeClass.live,
      ),
    );

    expect((await world.heard()).single.head.key, 3);
    await world.exchange().say(world.host, 'view.open', data: {});
    expect((await world.heard()).single.head.key, 3);
  });

  test('a locked key stores nothing and the envelope is taken later', () async {
    final envelope = await world.from('list.confirmed', data: _entry(world));
    world.phone.receiving.locked = true;

    await expectLater(exchange.take(envelope), throwsFormatException);
    expect(world.store.kept, isEmpty);

    world.phone.receiving.locked = false;
    expect(await exchange.take(envelope), isNotNull);
  });

  test('what was not stored is not taken', () async {
    final envelope = await world.from('list.confirmed', data: _entry(world));
    world.store.fails = true;

    await expectLater(exchange.take(envelope), throwsStateError);
    expect(world.posted, isEmpty);

    expect(await exchange.take(envelope), isNotNull);
  });

  test('a word that ended is told and not given', () async {
    world.down = true;
    await exchange.write(world.host, 'chat.write', data: _write());
    world.down = false;
    world.now += EnvelopeClass.kept.lasts.inMilliseconds;

    await exchange.flush(world.host);

    expect(world.posted, isEmpty);
    expect(world.ended, ['chat.write']);
    expect(await exchange.waiting(world.host), isEmpty);
  });

  test('a clock that had been wrong gives waiting words a new end', () async {
    world.now = wall + const Duration(days: 30).inMilliseconds;
    world.down = true;
    await exchange.write(world.host, 'chat.write', data: _write());
    world
      ..down = false
      ..now = wall;

    await exchange.flush(world.host);

    final taken = (await world.heard()).single;
    expect(taken.head.until, wall + EnvelopeClass.kept.lasts.inMilliseconds);
  });

  test('a head whose text garam deleted ends its number', () async {
    final envelope = await world.from('list.confirmed', data: _entry(world));
    world.now +=
        EnvelopeClass.kept.lasts.inMilliseconds +
        const Duration(hours: 1).inMilliseconds;

    await exchange.take(
      Envelope(head: envelope.head, signature: envelope.signature),
    );

    final marks = world.store.kept[world.host]!['marks']! as Json;
    expect(marks['through'], 1);
  });

  test('a PC that left the list is sent nothing', () async {
    final envelope = await world.from('list.confirmed', data: _entry(world));
    world.list.take(
      await world.list.signRemove(
        world.host,
        wall,
        world.host,
        world.pc.approval,
      ),
    );

    await expectLater(exchange.take(envelope), throwsA(Refusal.sender));
    await expectLater(
      exchange.say(world.host, 'view.open', data: {}),
      throwsA(Refusal.recipient),
    );
  });

  test('a word a PC left stays until it is said to be done', () async {
    final sent = await exchange.write(world.host, 'chat.write', data: _write());
    final envelope = await world.from(
      'receipt',
      data: {'outcome': 'refused', 'reason': 'too_late'},
      answers: sent,
    );
    final heard = (await exchange.take(envelope))!;
    expect((heard.number, heard.envelopeClass), (1, EnvelopeClass.kept));

    // The app ended before acting on it, and the PC sends it again.
    final again = world.exchange();
    expect(await again.take(envelope), isNull);
    final left = (await again.unhandled(world.host)).single;
    expect(left.word.id, heard.word.id);
    expect(left.word.answers, sent);
    expect(left.word.data, {'outcome': 'refused', 'reason': 'too_late'});
    expect(left.at, heard.at);

    await again.done(world.host, left.word.id);
    expect(await world.exchange().unhandled(world.host), isEmpty);
  });

  test('a word is stored before the PC is told it came', () async {
    var stored = -1;
    world.posting = () => stored =
        (world.store.kept[world.host]!['inbox']! as List<Object?>).length;

    await exchange.take(
      await world.from(
        'receipt',
        data: {'outcome': 'received'},
        answers: RandomId.random(),
      ),
    );

    expect(stored, 1);
  });

  test('what another ID of the phone kept is not taken up', () async {
    world.down = true;
    await exchange.write(world.host, 'chat.write', data: _write());
    world.down = false;
    // As a phone approved anew would find what the old one left.
    world.store.kept[world.host]!['own'] = world.host.text;

    final again = world.exchange();
    await again.flush(world.host);

    expect(world.posted, isEmpty);
    expect(await again.waiting(world.host), isEmpty);
  });

  test('nothing is written once the phone was forgotten', () async {
    await exchange.write(world.host, 'chat.write', data: _write());
    world.posted.clear();

    await world.store.clear();

    await expectLater(
      exchange.say(world.host, 'view.open', data: {}),
      throwsA(isA<StateForgotten>()),
    );
    await expectLater(
      exchange.take(await world.from('list.confirmed', data: _entry(world))),
      throwsA(isA<StateForgotten>()),
    );
    expect(world.store.kept, isEmpty);
    expect(world.posted, isEmpty);
  });

  test('a read that failed is tried again', () async {
    world.store.unreadable = world.host;

    await expectLater(exchange.waiting(world.host), throwsA(isA<StateLost>()));

    expect(await exchange.waiting(world.host), isEmpty);
  });

  test(
    'words said at once reach garam in the order of their numbers',
    () async {
      world.delays.addAll(const [Duration(milliseconds: 40), Duration.zero]);

      await Future.wait([
        exchange.say(world.host, 'view.open', data: {}),
        exchange.say(world.host, 'view.open', data: {}),
      ]);

      expect(
        [for (final one in world.posted) (await world.open(one)).head.number],
        [1, 2],
      );
    },
  );

  test('what only a PC says is not said by the phone', () async {
    await expectLater(
      exchange.say(world.host, 'list.confirmed', data: _entry(world)),
      throwsA(isA<Refusal>()),
    );
    await expectLater(
      exchange.write(world.host, 'list.confirmed', data: _entry(world)),
      throwsA(isA<Refusal>()),
    );

    expect(world.posted, isEmpty);
    expect(await exchange.waiting(world.host), isEmpty);
  });

  test('a PC whose state cannot be read stops no other PC', () async {
    world.store.unreadable = await world.addPc();

    final heard = await exchange.take(
      await world.from('list.confirmed', data: _entry(world)),
    );

    expect(heard!.word.name, 'list.confirmed');
  });

  test('a word that could never be sent is not kept', () async {
    await expectLater(
      exchange.write(
        world.host,
        'chat.write',
        // Fits with the smallest of the numbers beside it alone.
        data: _write('a' * (64 * 1024 - 4 - 150)),
      ),
      throwsA(Refusal.size),
    );
    await expectLater(
      exchange.write(world.host, 'receipt', data: {'outcome': 'received'}),
      throwsA(Refusal.word),
    );

    expect(await exchange.waiting(world.host), isEmpty);
  });

  test('a word garam never had is said not to have arrived', () async {
    world.down = true;
    await exchange.write(world.host, 'chat.write', data: _write());
    world.now += EnvelopeClass.kept.lasts.inMilliseconds;

    await exchange.flush(world.host);

    expect(world.arrived, [false]);
  });

  test('a word whose answer was lost may have arrived', () async {
    world.unanswered = true;
    await exchange.write(world.host, 'chat.write', data: _write());
    // Refused at the next try, which says nothing of the first.
    world
      ..unanswered = false
      ..down = true;
    await expectLater(exchange.flush(world.host), throwsA(isA<NotTaken>()));
    world.now += EnvelopeClass.kept.lasts.inMilliseconds;

    await exchange.flush(world.host);

    expect(world.arrived, [true]);
  });

  test('nothing is sealed again for the key the PC says it lacks', () async {
    await exchange.write(world.host, 'chat.write', data: _write());
    world.posted.clear();
    final held = world.pc.device.keyDocument;

    await exchange.take(
      await world.from(
        'resend',
        data: {
          'numbers': [1],
          'oldKey': 1,
          'keyDocument': held.json,
        },
        envelopeClass: EnvelopeClass.live,
      ),
    );

    expect(world.posted, isEmpty);
  });

  test('a key document that did not change gives nothing again', () async {
    await exchange.write(world.host, 'chat.write', data: _write());
    world.posted.clear();

    final heard = await exchange.take(
      await world.from(
        'resend',
        data: {'oldKey': 9, 'keyDocument': world.pc.device.keyDocument.json},
        envelopeClass: EnvelopeClass.live,
      ),
    );

    expect(world.posted, isEmpty);
    // Its live number is one of those a gap is read from.
    expect(heard!.number, isPositive);
  });

  test('an entry that is not here is followed to, and looked for', () async {
    final envelope = await world.from(
      'list.confirmed',
      data: _entry(world),
      listed: Hash.read('A' * 43),
    );

    await expectLater(exchange.take(envelope), throwsA(Refusal.listUnknown));

    expect(world.follows, 1);
  });

  test('a refused envelope is left where it may yet be taken', () {
    expect(mayPass(Refusal.clock), isTrue);
    expect(mayPass(Refusal.listUnknown), isTrue);
    expect(mayPass(Refusal.key), isTrue);
    expect(mayPass(Refusal.seen), isFalse);
    expect(mayPass(Refusal.sender), isFalse);
  });

  test('a PC removed as its envelope is opened is not heard', () async {
    final envelope = await world.from('list.confirmed', data: _entry(world));
    final remove = await world.list.signRemove(
      world.host,
      wall,
      world.host,
      world.pc.approval,
    );
    // Removed after the take began, and before it commits.
    // As a list that was taken again is another object.
    final next = DeviceList.read(account, world.list.entries)..take(remove);
    world.phone.receiving.opening = () => world.list = next;

    await expectLater(exchange.take(envelope), throwsA(Refusal.sender));

    expect(world.store.kept, isEmpty);
  });
}
