import 'package:flutter_secure_storage/flutter_secure_storage.dart';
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
      await expectLater(
        exchange.write(world.host, 'chat.write', data: _write('하나')),
        throwsA(anything),
      );
      await expectLater(
        exchange.write(world.host, 'chat.write', data: _write('둘')),
        throwsA(anything),
      );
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
    await expectLater(
      exchange.write(world.host, 'chat.write', data: _write()),
      throwsA(anything),
    );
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
    await expectLater(
      exchange.write(world.host, 'chat.write', data: _write()),
      throwsA(anything),
    );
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

  test('what is kept of a PC is written whole and can be forgotten', () async {
    FlutterSecureStorage.setMockInitialValues({'other': 'kept'});
    final store = SecurePeerStore();
    final state = PeerState(
      marks: const Marks(through: 1, known: 2),
      rows: [Row(2, until: wall, id: RandomId.random())],
      next: const {EnvelopeClass.kept: 3},
      lastAt: wall,
      waiting: [Waiting(number: 2, id: RandomId.random(), name: 'chat.write')],
      confirmed: [world.list.newest],
      keyDocument: world.pc.device.keyDocument,
    );

    await store.write(world.host, state);
    expect((await store.read(world.host))!.json, state.json);
    await store.clear();

    expect(await store.read(world.host), isNull);
    expect(await const FlutterSecureStorage().read(key: 'other'), 'kept');
  });
}
