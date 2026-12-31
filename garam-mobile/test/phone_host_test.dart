import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/link/phone_host.dart';
import 'package:garam_mobile/notices/phone_push.dart';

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

  /// Set, following fails with it.
  Object? failing;

  /// Whether a list is kept where garam is not reached.
  var keeping = true;
  var keptStanding = Standing.latest;

  /// What was last chosen about notifications.
  PushChoice? choice = PushChoice.on;

  /// Set, garam tells of the connections only once this does.
  Completer<void>? counting;

  /// Set, that count fails once it is told of.
  var countFails = false;

  late final host = PhoneHost(
    changes: changes,
    push: PhonePush(
      relay: Relay((method, path, [body]) async => (204, <String, Object?>{})),
      system: _Silent(),
      platform: 'android',
      chosen: () async => choice,
      keep: (next) async => choice = next,
      language: () => 'ko',
    ),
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
      if (failing case final failure?) throw failure;
      return listed
          ? (list: world.list, own: world.phone.device.id, standing: standing)
          : null;
    },
    kept: () async => keeping
        ? (list: world.list, own: world.phone.device.id, standing: keptStanding)
        : null,
    connected: () async {
      if (counting case final held?) {
        await held.future;
        if (countFails) throw const SocketException('gone');
      }
      return online;
    },
    keys: (
      identity: (_) async => world.phone.identity,
      receiving: (_, number) async {
        read.add(number);
        return world.phone.receiving;
      },
      approval: (_, _, _) async => world.phone.approval,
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

/// A build that wakes no phone.
class _Silent implements PushSystem {
  @override
  Future<String> may() async => 'never';
  @override
  Future<bool> prompts() async => false;
  @override
  Future<bool> ask() async => false;
  @override
  Future<String?> start() async => null;
  @override
  Future<void> stop() async {}
  @override
  Future<void> openSettings() async {}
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

  test('a PC whose state cannot be read is to be connected again', () async {
    phone.world.store.broken = phone.world.host;
    // Before any stream says ready.
    await _until(
      () => switch (phone.home) {
        HostHome(:final lost) => lost.join() == 'PC',
        _ => false,
      },
    );
  });

  test('a word of a PC that cannot be read says the same', () async {
    await _until(() => phone.posted == 1);
    phone.say('ready', {'now': '2026-01-01T00:00:00Z', 'kept': <Object>[]});
    await _until(() => phone.posted >= 2);
    phone.world.store.broken = phone.world.host;

    phone.say(
      'envelope',
      (await phone.world.from(
        'list.confirmed',
        data: {'entry': phone.world.list.newest.text},
      )).json,
    );

    await _until(
      () => switch (phone.home) {
        HostHome(:final lost) => lost.join() == 'PC',
        _ => false,
      },
    );
  });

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

  test('signing out forgets a yes to notifications', () async {
    await _until(() => phone.streams.isNotEmpty);
    expect(phone.choice, PushChoice.on);

    phone.sign(in_: false);

    await _until(() => phone.choice == null);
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

  for (final standing in [
    Standing.forked,
    Standing.otherAccount,
    Standing.otherList,
    Standing.off,
  ]) {
    test('a list that turned ${standing.name} is taken off the screen, and '
        'nothing is sent', () async {
      await _until(() => phone.posted == 1);
      expect(phone.home, isA<HostHome>());
      phone.standing = standing;

      phone.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});
      // Another list is said as such, at once.
      await _until(
        () => standing == Standing.otherList
            ? phone.home is OtherListHome
            : phone.home is NoHomeHost,
      );
      await Future<void>.delayed(const Duration(milliseconds: 20));

      expect(phone.closed, 1);
      expect(phone.streams, hasLength(1));
      expect(phone.posted, 1);
      await expectLater(phone.host.send('c', 'hi'), throwsStateError);
    });
  }

  test('nothing is said of the PCs before the list is read', () async {
    await phone.stop();
    phone = _Phone()..following = Completer<void>();
    await phone.start();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(phone.home, isNull);

    phone.following!.complete();

    await _until(() => phone.home is HostHome);
  });

  for (final (kept, standing, what) in [
    (true, Standing.latest, 'its PCs, not fetched'),
    (false, Standing.latest, 'no PC'),
    (true, Standing.otherAccount, 'nothing'),
  ]) {
    test('out of reach of garam, a list ${kept ? standing.name : 'not kept'} '
        'shows $what', () async {
      await phone.stop();
      phone = _Phone()
        ..failing = const SocketException('away')
        ..keeping = kept
        ..keptStanding = standing;
      await phone.start();
      await Future<void>.delayed(const Duration(milliseconds: 20));

      if (!kept) {
        expect(phone.home, isA<NoHomeHost>());
      } else if (standing == Standing.latest) {
        expect(_missing(phone.home), ['PC']);
      } else {
        expect(phone.home, isNull);
      }
    });
  }

  for (final fails in [false, true]) {
    test('a count of an ended session that ${fails ? 'fails' : 'comes'} late '
        'is dropped', () async {
      await _until(() => phone.posted == 1);
      final counting = phone.counting = Completer<void>();
      phone.countFails = fails;
      phone.say('ready', {'now': '2026-01-01T00:00:00Z', 'kept': <Object>[]});
      await Future<void>.delayed(const Duration(milliseconds: 20));

      phone.counting = null;
      phone.sign(in_: true);
      await _until(() => phone.streams.length == 2 && phone.posted == 2);
      phone.online.add(phone.world.host.text);
      counting.complete();
      await Future<void>.delayed(const Duration(milliseconds: 20));

      // The new session's PC is asked once, by itself.
      expect(phone.posted, 2);
    });
  }

  test('a list that turned is off the screen while a post is still '
      'out', () async {
    await _until(() => phone.posted == 1);
    final holding = phone.holding = Completer<void>();
    phone.say('device', {'device': phone.world.host.text, 'connected': true});
    await _until(() => phone.posted == 2);
    phone.standing = Standing.forked;

    phone.say('list', {'id': 'i', 'hash': 'h', 'sequence': 3});

    await _until(() => phone.home is NoHomeHost);
    holding.complete();
  });

  for (final status in [429, 503]) {
    test('after a $status garam is left alone as long as it asked', () async {
      await phone.stop();
      phone = _Phone()
        ..look = const Duration(milliseconds: 2)
        ..failing = RelayRefused(
          status,
          null,
          const Duration(milliseconds: 300),
        );
      await phone.start();
      await Future<void>.delayed(const Duration(milliseconds: 60));
      expect(phone.follows, 1);

      await _until(() => phone.follows > 1);
    });
  }

  test('a failure without a wait is asked about later each time', () async {
    await phone.stop();
    phone = _Phone()
      ..look = const Duration(milliseconds: 20)
      ..failing = const RelayRefused(503);
    await phone.start();
    await Future<void>.delayed(const Duration(milliseconds: 250));

    // At 0, 20, 60 and 140 ms, not every 20.
    expect(phone.follows, lessThan(6));
  });

  test('a list not this phone\'s is looked at again much later', () async {
    await phone.stop();
    phone = _Phone()
      ..look = const Duration(milliseconds: 5)
      ..standing = Standing.forked;
    await phone.start();
    await Future<void>.delayed(const Duration(milliseconds: 60));

    expect(phone.follows, 1);
  });

  test('words for no PC are refused', () async {
    phone.sign(in_: false);

    await expectLater(phone.host.send('c', 'hi'), throwsStateError);
  });
}
