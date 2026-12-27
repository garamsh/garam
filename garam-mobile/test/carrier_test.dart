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

  /// Run as a stream is opened.
  void Function()? opening;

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
  final presence = <(Hash, bool)>[];

  Carrier carrier({Duration quiet = const Duration(seconds: 5)}) => Carrier(
    call: (method, path, [body]) async {
      final json = jsonDecode(jsonEncode(body)) as Json;
      if (path.endsWith('/taken')) {
        taken.addAll(json['envelopes']! as List<Object?>);
        return (204, const <String, Object?>{});
      }
      if (taking == 201) sent.add(json['envelope']! as Json);
      return (taking, const <String, Object?>{});
    },
    open: (path) async {
      opening?.call();
      final number = streams.length;
      final stream = StreamController<List<int>>(
        onCancel: () => closed.add(number),
      );
      streams.add(stream);
      return stream.stream;
    },
    follow: () async {
      follows++;
      if (!listed) return null;
      return (list: world.list, own: world.phone.device.id, standing: standing);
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
      heard.add(one);
    },
    onLost: lost.add,
    onPresence: (device, connected) => presence.add((device, connected)),
    quiet: quiet,
    jitter: () => 0,
    wait: (time) async {
      waits.add(time);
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

  test('a list that moved is followed', () async {
    await connect();
    final before = garam.follows;

    garam.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});

    await until(() => garam.follows == before + 1);
    expect(garam.closed, isEmpty);
  });

  test('a list that parted ends the stream and opens none', () async {
    await connect();
    garam.standing = Standing.forked;

    garam.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});

    await until(() => garam.waits.length > 2);
    expect(garam.closed, [0]);
    expect(garam.streams, hasLength(1));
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
