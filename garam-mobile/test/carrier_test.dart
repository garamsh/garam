import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/host/link/carrier.dart';
import 'package:garam_mobile/host/link/exchange.dart';
import 'package:garam_remote/garam_remote.dart';

import 'host_world.dart';

/// garam as the carrier meets it: the streams it opens and what is asked.
class Garam {
  Garam(this.world);

  final HostWorld world;

  Standing standing = Standing.latest;
  var listed = true;
  var follows = 0;

  Object session = 1;

  /// The ID the list gives the phone, the world's where null.
  Hash? own;

  /// Set, a sent envelope or a stream is answered once it completes.
  Completer<void>? holding, holdingOpen;

  /// What a sent envelope is answered with beside its status.
  Map<String, Object?> answer = const {};
  final clocks = <bool>[];

  /// Run as a stream is opened.
  void Function()? opening;

  /// Set, whatever is heard meets a bug.
  var bug = false;

  /// Set, following the list meets a bug once.
  var broken = false;

  /// The status a sent envelope is answered with.
  var taking = 201;

  final streams = <StreamController<List<int>>>[];
  final closed = <int>[];
  final sent = <Json>[];
  final taken = <Object?>[];
  final waits = <Duration>[];
  final heard = <Heard>[];
  final lost = <Hash>[];

  /// Set, what is heard is not acted on.
  var failing = false;

  /// Set, the first kept word is one the app has a bug for.
  var error = false;
  final presence = <(Hash, bool)>[];

  /// Set, no pause ends before this completes.
  Completer<void>? pausing;

  Carrier carrier({
    Duration quiet = const Duration(seconds: 5),
    Duration steady = Duration.zero,
  }) => Carrier(
    session: () => session,
    steady: steady,
    onClock: clocks.add,
    now: () => DateTime.fromMillisecondsSinceEpoch(world.now, isUtc: true),
    call: (method, path, [body]) async {
      final json = jsonDecode(jsonEncode(body)) as Json;
      if (path.endsWith('/taken')) {
        taken.addAll(json['envelopes']! as List<Object?>);
        return (204, const <String, Object?>{});
      }
      if (holding case final held?) await held.future;
      if (taking == 201) sent.add(json['envelope']! as Json);
      return (taking, answer);
    },
    open: (path) async {
      opening?.call();
      if (holdingOpen case final held?) await held.future;
      final number = streams.length;
      final stream = StreamController<List<int>>(
        onCancel: () => closed.add(number),
      );
      streams.add(stream);
      return stream.stream;
    },
    follow: () async {
      follows++;
      if (broken) {
        broken = false;
        throw TypeError();
      }
      if (!listed) return null;
      return (
        list: world.list,
        own: own ?? world.phone.device.id,
        standing: standing,
      );
    },
    exchange: (list, post, follow) => Exchange(
      account: account,
      own: world.phone.device.id,
      list: list,
      identity: world.phone.identity,
      receiving: (number, suite) => world.phone.receiving,
      store: world.store,
      now: () => world.now,
      post: post,
      follow: follow,
    ),
    onHeard: (one) async {
      if (failing) throw const FormatException('not stored');
      if (bug || error && one.number == 1) throw TypeError();
      heard.add(one);
    },
    onLost: lost.add,
    onPresence: (device, connected) => presence.add((device, connected)),
    quiet: quiet,
    jitter: () => 0,
    wait: (time) async {
      waits.add(time);
      await pausing?.future;
      await Future<void>.delayed(const Duration(milliseconds: 1));
    },
  );

  void say(String name, Object? data, [int? stream]) =>
      streams[stream ?? streams.length - 1].add(
        utf8.encode('event: $name\ndata: ${jsonEncode(data)}\n\n'),
      );
}

Future<void> until(bool Function() done) async {
  for (var tries = 0; !done(); tries++) {
    if (tries > 500) fail('it did not come about');
    await Future<void>.delayed(const Duration(milliseconds: 2));
  }
}

Json _entry(HostWorld world) => {'entry': world.list.newest.text};

const _ready = {'now': '2027-01-15T08:00:00Z', 'kept': <Object>[]};

Future<Envelope> _receipt(HostWorld world) => world.from(
  'receipt',
  data: {'outcome': 'done'},
  answers: RandomId.random(),
);

/// Long enough for what was said to be acted on.
Future<void> settle() => Future<void>.delayed(const Duration(milliseconds: 50));

void main() {
  late HostWorld world;
  late Garam garam;
  late Carrier carrier;

  setUp(() async {
    await (world = HostWorld()).start();
    garam = Garam(world);
    carrier = garam.carrier();
    addTearDown(() => carrier.stop());
  });

  Future<void> connect() async {
    unawaited(carrier.run());
    await until(() => garam.streams.isNotEmpty);
  }

  Json write() => {'chat': 'c1', 'text': '안녕', 'writtenAt': wall};

  test('what waits is given once garam has sent all it held', () async {
    garam.taking = 503;
    await connect();
    await carrier.exchange.write(world.host, 'chat.write', data: write());
    garam.taking = 201;
    await settle();
    expect(garam.sent, isEmpty);

    garam.say('ready', _ready);

    await until(() => garam.sent.isNotEmpty);
  });

  test('a word that waited is acted on once garam has sent all', () async {
    await connect();

    garam.say('envelope', (await _receipt(world)).json);
    await until(() => garam.taken.isNotEmpty);

    expect(garam.taken.single, {
      'from': world.host.text,
      'class': 'kept',
      'number': 1,
      'ciphertextHash': isA<String>(),
    });
    expect(garam.heard, isEmpty);

    garam.say('ready', _ready);
    await until(() => garam.heard.isNotEmpty);
    await settle();

    expect(garam.heard.single.word.name, 'receipt');
    expect(await carrier.exchange.unhandled(world.host), isEmpty);
  });

  test('a word that was not acted on is told of again, in order', () async {
    await connect();
    garam.failing = true;
    garam.say('ready', _ready);
    garam.say('envelope', (await _receipt(world)).json);
    await until(() => garam.taken.length == 1);
    await settle();
    expect(garam.heard, isEmpty);
    expect(garam.streams, hasLength(1));

    garam.failing = false;
    garam.say('envelope', (await _receipt(world)).json);

    await until(() => garam.heard.length == 2);
    expect([for (final one in garam.heard) one.number], [1, 2]);
  });

  test('what was left undone is acted on before the stream', () async {
    // As the run of the app before this one did.
    await world.exchange().take(await _receipt(world));
    var opened = -1;
    garam.opening = () => opened = garam.heard.length;

    await connect();

    expect(opened, 1);
    expect(await carrier.exchange.unhandled(world.host), isEmpty);
  });

  test('state that cannot be read is told of and leaves the word', () async {
    world.store.broken = world.host;
    await connect();
    // Once as the app started.
    expect(garam.lost, [world.host]);

    garam.say('envelope', (await _receipt(world)).json);

    await until(() => garam.lost.length == 2);
    expect(garam.taken, isEmpty);
  });

  test('a phone that was forgotten ends its stream for good', () async {
    await connect();
    await world.store.clear();

    garam.say('envelope', (await _receipt(world)).json);
    await settle();

    expect(garam.closed, [0]);
    expect(garam.streams, hasLength(1));
    expect(garam.waits, isEmpty);
  });

  test('what garam refused is known not to be there', () async {
    garam.taking = 409;
    await connect();

    await carrier.exchange.write(world.host, 'chat.write', data: write());

    expect((await carrier.exchange.waiting(world.host)).single.tried, isFalse);
    expect(garam.sent, isEmpty);
  });

  test('what garam failed on may be there', () async {
    garam.taking = 503;
    await connect();

    await carrier.exchange.write(world.host, 'chat.write', data: write());

    expect((await carrier.exchange.waiting(world.host)).single.tried, isTrue);
  });

  test('a key that is locked leaves the envelope with garam', () async {
    await connect();
    world.phone.receiving.locked = true;

    garam.say(
      'envelope',
      (await world.from('list.confirmed', data: _entry(world))).json,
    );

    await until(() => garam.streams.length > 1);
    expect(garam.taken, isEmpty);
    expect(garam.heard, isEmpty);
  });

  test('an envelope that is refused is named and not acted on', () async {
    await connect();
    final envelope = await world.from(
      'view',
      data: {'number': 1, 'whole': false, 'page': 1, 'pages': 1, 'at': wall},
      envelopeClass: EnvelopeClass.live,
    );
    // A live word is acted on as it comes.
    garam.say('envelope', envelope.json);
    await until(() => garam.taken.length == 1);

    garam.say('envelope', envelope.json);

    await until(() => garam.taken.length == 2);
    expect(garam.heard, hasLength(1));
  });

  test('an entry that is not here is looked for, and waited for', () async {
    await connect();
    final envelope = await world.from(
      'list.confirmed',
      data: _entry(world),
      listed: Hash.read('A' * 43),
    );
    final before = garam.follows;

    garam.say('envelope', envelope.json);
    await settle();

    expect(garam.follows, before + 1);
    expect(garam.taken, isEmpty);
    expect(garam.heard, isEmpty);
  });

  test('a browser that left is followed', () async {
    await connect();
    final before = garam.follows;

    garam.say('leaving', {'document': 'd', 'signature': 's'});

    await until(() => garam.follows == before + 1);
  });

  Future<Envelope> erase() => world.from(
    'erase',
    data: {'items': <Object>[], 'all': true},
    envelopeClass: EnvelopeClass.latest,
  );

  test('an erase is kept until it is carried out', () async {
    await connect();
    garam.failing = true;
    garam.say('ready', _ready);
    garam.say('envelope', (await erase()).json);
    await until(() => garam.taken.isNotEmpty);
    expect(await carrier.exchange.unhandled(world.host), hasLength(1));

    garam.failing = false;
    garam.say('ready', _ready);
    await until(() => garam.heard.isNotEmpty);
    await settle();

    expect(garam.heard.single.envelopeClass, EnvelopeClass.latest);
    expect(await carrier.exchange.unhandled(world.host), isEmpty);
  });

  test('an Error from what is heard stops nothing', () async {
    garam.error = true;
    await connect();
    garam.say('ready', _ready);

    garam.say('envelope', (await _receipt(world)).json);
    garam.say('envelope', (await _receipt(world)).json);

    await until(() => garam.heard.length == 1);
    await until(() => garam.taken.length == 2);
    expect(garam.heard.single.number, 2);
    expect(garam.streams, hasLength(1));
  });

  test('a phone that was linked again is left to another carrier', () async {
    await connect();
    garam.own = world.host;

    await garam.streams.single.close();
    await carrier.run();

    expect(garam.streams, hasLength(1));
  });

  test('what is addressed to another device is not named', () async {
    await connect();
    final envelope = await world.from('list.confirmed', data: _entry(world));
    final other = world.exchange(own: world.host);

    await expectLater(other.take(envelope), throwsA(Refusal.recipient));
    expect(mayPass(Refusal.recipient), isTrue);
  });

  test('what did not reach garam is given again while connected', () async {
    await connect();
    garam.say('ready', _ready);
    await settle();
    garam.taking = 503;
    garam.answer = {'retryAfter': 40};

    await carrier.exchange.write(world.host, 'chat.write', data: write());
    await until(() => garam.waits.length > 1);
    garam.taking = 201;

    await until(() => garam.sent.isNotEmpty);
    expect(garam.waits.first, const Duration(seconds: 40));
    expect(garam.streams, hasLength(1));
  });

  test('a stream held for under a minute does not begin again at 1', () async {
    carrier = garam.carrier(steady: const Duration(minutes: 1));
    await connect();
    for (var number = 0; number < 3; number++) {
      await until(() => garam.streams.length == number + 1);
      garam.say('ready', _ready);
      await settle();
      await garam.streams[number].close();
    }
    await until(() => garam.streams.length == 4);

    expect([for (final wait in garam.waits) wait.inSeconds], [1, 2, 4]);
  });

  test('where garam has nothing for the phone it ends', () async {
    garam.standing = Standing.off;
    final held = Carrier.running;

    await carrier.run();

    expect(garam.streams, isEmpty);
    expect(garam.waits, isEmpty);
    expect(Carrier.running, held - 1);
  });

  test('a stop as the stream is opened leaves it closed', () async {
    final held = garam.holdingOpen = Completer<void>();
    unawaited(carrier.run());
    await until(() => garam.follows == 1);
    await settle();

    final stopped = carrier.stop();
    held.complete();
    await stopped;

    expect(garam.closed, [0]);
  });

  test('a stop at any turn of the opening leaves the stream closed', () async {
    for (var turns = 0; turns < 12; turns++) {
      final held = garam.holdingOpen = Completer<void>();
      final opened = garam.streams.length;
      final one = garam.carrier(quiet: const Duration(minutes: 1));
      final follows = garam.follows;
      unawaited(one.run());
      await until(() => garam.follows > follows);
      await settle();

      held.complete();
      for (var turn = 0; turn < turns; turn++) {
        await Future<void>.microtask(() {});
      }
      await one.stop().timeout(const Duration(seconds: 2));

      expect(garam.closed, contains(opened), reason: '$turns turns');
    }
  });

  test('an Error in following the list ends nothing', () async {
    garam.broken = true;

    await connect();

    expect(garam.follows, 2);
  });

  test('an Error from a live word stops nothing', () async {
    await connect();
    final envelope = await world.from(
      'view',
      data: {'number': 1, 'whole': false, 'page': 1, 'pages': 1, 'at': wall},
      envelopeClass: EnvelopeClass.live,
    );
    garam.bug = true;

    garam.say('envelope', envelope.json);

    await until(() => garam.taken.isNotEmpty);
    expect(garam.streams, hasLength(1));
  });

  test('forgetting waits for what is out, and nothing follows', () async {
    await connect();
    final held = garam.holding = Completer<void>();
    final written = carrier.exchange.write(
      world.host,
      'chat.write',
      data: write(),
    );
    await settle();
    var halted = false;

    final halt = Carrier.haltAll().then((_) => halted = true);
    await settle();
    expect(halted, isFalse);
    held.complete();
    await halt;
    await written;

    await carrier.exchange.write(world.host, 'chat.write', data: write());
    expect(garam.sent, hasLength(1));
  });

  // A sign-out stops the carrier before the phone is forgotten.
  test('forgetting waits for what a stopped carrier has out', () async {
    await connect();
    final held = garam.holding = Completer<void>();
    final written = carrier.exchange.write(
      world.host,
      'chat.write',
      data: write(),
    );
    await settle();
    var halted = false;
    final stopped = carrier.stop();

    final halt = Carrier.haltAll().then((_) => halted = true);
    await settle();
    expect(halted, isFalse);
    held.complete();
    await Future.wait([halt, stopped, written]);
  });

  test('nothing of one session is sent with another', () async {
    await connect();
    garam.session = 2;

    await carrier.exchange.write(world.host, 'chat.write', data: write());

    expect(garam.sent, isEmpty);
    expect((await carrier.exchange.waiting(world.host)).single.tried, isFalse);
  });

  test('a clock that is wrong is told of', () async {
    await connect();

    garam.say('ready', _ready);
    garam.say('ready', {'now': '2027-01-15T09:00:00Z', 'kept': <Object>[]});
    await until(() => garam.clocks.length == 2);

    expect(garam.clocks, [false, true]);
  });

  test('what garam has and the phone lacks is asked for', () async {
    await connect();

    garam.say('ready', {
      'now': '2027-01-15T08:00:00Z',
      'kept': [
        {'from': world.host.text, 'number': 2},
      ],
    });
    await until(() => garam.sent.isNotEmpty);

    final asked = await world.open(Envelope.of(garam.sent.single));
    expect(asked.word.name, 'resend');
    expect(asked.word.data!['numbers'], [1, 2]);
  });

  test('a list that moved is followed', () async {
    await connect();
    final before = garam.follows;

    garam.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});

    await until(() => garam.follows == before + 1);
    expect(garam.closed, isEmpty);
  });

  for (final standing in [
    Standing.forked,
    Standing.otherList,
    Standing.otherAccount,
    Standing.off,
  ]) {
    test('a list that turned ${standing.name} ends it, and nothing '
        'more is sent', () async {
      final held = Carrier.running;
      await connect();
      garam.standing = standing;

      garam.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});
      await carrier.run();
      await carrier.exchange.write(world.host, 'chat.write', data: write());

      expect(garam.closed, [0]);
      expect(garam.streams, hasLength(1));
      expect(garam.sent, isEmpty);
      expect(Carrier.running, held - 1);
    });
  }

  test('a list that turned sends nothing from that moment on', () async {
    await connect();
    final pausing = garam.pausing = Completer<void>();
    garam.standing = Standing.forked;

    garam.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});
    await settle();
    await carrier.exchange.write(world.host, 'chat.write', data: write());

    expect(garam.sent, isEmpty);
    pausing.complete();
  });

  test('a phone in no list connects to nothing', () async {
    garam.listed = false;

    await carrier.run();

    expect(garam.streams, isEmpty);
    expect(garam.waits, isEmpty);
  });

  test('a lost stream is opened again, later each time up to 30', () async {
    await connect();
    for (var number = 0; number < 7; number++) {
      await until(() => garam.streams.length == number + 1);
      await garam.streams[number].close();
    }
    await until(() => garam.streams.length == 8);

    expect(
      [for (final wait in garam.waits) wait.inSeconds],
      [1, 2, 4, 8, 16, 30, 30],
    );

    garam.say('ready', _ready);
    await settle();
    await garam.streams[7].close();
    await until(() => garam.streams.length == 9);
    expect(garam.waits.last, const Duration(seconds: 1));
  });

  test('a stream that says nothing is opened again', () async {
    carrier = garam.carrier(quiet: const Duration(milliseconds: 40));

    await connect();

    await until(() => garam.streams.length > 1);
    expect(garam.closed, contains(0));
  });

  test('stopping lets go of the stream and opens no other', () async {
    await connect();

    await carrier.stop();
    await settle();

    expect(garam.closed, [0]);
    expect(garam.streams, hasLength(1));
  });

  test('a PC that comes or goes is told of', () async {
    await connect();

    garam.say('device', {'device': world.host.text, 'connected': true});

    await until(() => garam.presence.isNotEmpty);
    expect(garam.presence, [(world.host, true)]);
  });
}
