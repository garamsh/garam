import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/phone_host.dart';

import 'host_world.dart';

/// A signed-in account, the phone's list and garam's stream.
class _Phone {
  final world = HostWorld();
  final changes = ValueNotifier(0);
  var session = 1;
  var signedIn = true;
  var listed = true;
  var standing = Standing.latest;

  /// The IDs garam says are connected.
  final online = <String>{};

  /// The receiving keys that were read, by number.
  final read = <int>[];

  final streams = <StreamController<List<int>>>[];
  var closed = 0;

  /// The envelopes garam was given, and set, it answers only once this
  /// does.
  var posted = 0;
  Completer<void>? holding;

  var look = const Duration(hours: 1);

  /// Set, the list is not read until this completes.
  Completer<void>? following;
  var follows = 0;

  late final host = PhoneHost(
    changes: changes,
    session: () => session,
    signedIn: () => signedIn,
    call: (method, path, [body]) async {
      if (path.endsWith('/envelopes')) {
        posted++;
        await holding?.future;
      }
      return (201, const <String, Object?>{});
    },
    open: (path) async {
      final stream = StreamController<List<int>>(onCancel: () => closed++);
      streams.add(stream);
      return stream.stream;
    },
    follow: () async {
      follows++;
      await following?.future;
      return listed
          ? (list: world.list, own: world.phone.device.id, standing: standing)
          : null;
    },
    connected: () async => online,
    keys: (
      identity: (_) async => world.phone.identity,
      receiving: (_, number) async {
        read.add(number);
        return world.phone.receiving;
      },
      approval: (_, _) async => world.phone.approval,
    ),
    store: world.store,
    now: () => DateTime.fromMillisecondsSinceEpoch(world.now, isUtc: true),
    look: look,
  );

  /// What the home was last.
  Home? home;
  StreamSubscription<Home>? _watch;

  Future<void> start() async {
    await world.start();
    _watch = host.watchHome().listen((next) => home = next);
    unawaited(host.run());
  }

  void say(String name, Object data) => streams.last.add(
    utf8.encode('event: $name\ndata: ${jsonEncode(data)}\n\n'),
  );

  void sign({required bool in_}) {
    session++;
    signedIn = in_;
    changes.value++;
  }

  Future<void> stop() async {
    await _watch?.cancel();
    await host.dispose();
  }
}

Future<void> _until(bool Function() done) async {
  for (var tries = 0; !done(); tries++) {
    if (tries > 2000) fail('nothing came of it');
    await Future<void>.delayed(const Duration(milliseconds: 2));
  }
}

/// The names of the PCs the home waits for.
List<String> _missing(Home? home) => switch (home) {
  HostHome(:final missing) => missing,
  _ => const [],
};

void main() {
  late _Phone phone;
  setUp(() async => await (phone = _Phone()).start());
  tearDown(() => phone.stop());

  test('a listed phone takes the stream of its PCs', () async {
    await _until(() => phone.streams.isNotEmpty);

    expect(_missing(phone.home), ['PC']);
    expect(phone.read, [1]);
  });

  for (final (where, there, words) in [
    ('connected', true, 2),
    ('away', false, 1),
  ]) {
    test('a PC that is $where as the stream holds is asked so', () async {
      if (there) phone.online.add(phone.world.host.text);
      await _until(() => phone.posted == 1);
      phone.say('ready', {'now': '2026-01-01T00:00:00Z', 'kept': <Object>[]});

      // Once for the new connection, and once more for a PC that came.
      await _until(() => phone.posted >= 1 + words);
      await Future<void>.delayed(const Duration(milliseconds: 20));
      expect(phone.posted, 1 + words);
    });
  }

  test('nothing of a session is shown once it ended', () async {
    await _until(() => phone.posted == 1);
    // garam is slow to answer as the lost stream is opened again.
    phone.following = Completer<void>();
    final follows = phone.follows;
    await phone.streams.last.close();
    await _until(() => phone.follows > follows);

    phone.sign(in_: false);
    await _until(() => phone.home is NoHomeHost);

    phone.following!.complete();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(phone.home, isA<NoHomeHost>());
    expect(phone.streams, hasLength(1));
  });

  test('another session is served anew', () async {
    await _until(() => phone.streams.isNotEmpty);

    phone.sign(in_: true);

    await _until(() => phone.streams.length == 2);
    expect(phone.closed, 1);
  });

  test('a phone in no list looks again until it is', () async {
    await phone.stop();
    phone = _Phone()
      ..listed = false
      ..look = const Duration(milliseconds: 5);
    await phone.start();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(phone.streams, isEmpty);
    expect(phone.home, isA<NoHomeHost>());

    phone.listed = true;

    await _until(() => phone.streams.isNotEmpty);
  });

  for (final standing in [
    Standing.forked,
    Standing.otherAccount,
    Standing.otherList,
    Standing.off,
  ]) {
    test('a list that is ${standing.name} reaches no PC', () async {
      await phone.stop();
      phone = _Phone()..standing = standing;
      await phone.start();
      await Future<void>.delayed(const Duration(milliseconds: 20));

      expect(phone.streams, isEmpty);
      expect(phone.read, isEmpty);
    });
  }

  test('one who signs in is served at once', () async {
    await phone.stop();
    phone = _Phone()..signedIn = false;
    await phone.start();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(phone.streams, isEmpty);

    phone.sign(in_: true);

    await _until(() => phone.streams.isNotEmpty);
  });

  test('words for no PC are refused', () async {
    phone.sign(in_: false);

    await expectLater(phone.host.send('c', 'hi'), throwsStateError);
  });
}
