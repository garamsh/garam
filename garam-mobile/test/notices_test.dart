import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_mobile/notices/notices_port.dart';
import 'package:garam_mobile/notices/phone_push.dart';
import 'package:garam_remote/garam_remote.dart';

/// Android 13 and on where [asks], else 11 and 12, which allow
/// notifications until the settings say no.
class _System implements PushSystem {
  _System({this.asks = true, String? state, this.allows = true})
    : state = state ?? (asks ? 'off' : 'allowed');

  final bool asks;
  String state;
  bool allows;
  final did = <String>[];

  @override
  Future<String> may() async => state;

  @override
  Future<bool> prompts() async => asks;

  @override
  Future<bool> ask() async {
    did.add('ask');
    if (allows) state = 'allowed';
    return allows;
  }

  @override
  Future<String?> start() async {
    did.add('start');
    return 'token';
  }

  @override
  Future<void> stop() async => did.add('stop');

  @override
  Future<void> openSettings() async => did.add('settings');
}

void main() {
  final own = Hash.read('A' * 43);
  final path = '/v1/me/remote/devices/${own.text}/push-token';
  final given = 'PUT $path {platform: android, token: token, language: ko}';
  late List<String> calls;
  PushChoice? kept;
  var status = 204;

  setUp(() {
    calls = [];
    kept = null;
    status = 204;
  });

  PhonePush push(_System system, {String platform = 'android'}) => PhonePush(
    relay: Relay((method, path, [body]) async {
      calls.add('$method $path ${body ?? ''}'.trim());
      return (status, <String, Object?>{});
    }),
    system: system,
    platform: platform,
    chosen: () async => kept,
    keep: (choice) async => kept = choice,
    language: () => 'ko',
  );

  test('a build that sends none has no row and asks nothing', () async {
    final system = _System(state: 'never');
    final phone = push(system);
    await phone.linked(own);
    expect(phone.state, isNull);
    expect(phone.due, isFalse);
    expect(system.did, isEmpty);
    expect(calls, isEmpty);
  });

  test('an iPhone’s token is told as one', () async {
    final phone = push(_System(), platform: 'ios');
    await phone.linked(own);
    await phone.turn(true);
    expect(calls, [given.replaceFirst('android', 'ios')]);
  });

  for (final asks in [true, false]) {
    final version = asks ? '13 and on' : '11 and 12';

    test('Android $version makes no token before the person says', () async {
      final system = _System(asks: asks);
      final phone = push(system);
      expect(phone.due, isFalse, reason: 'not connected yet');
      await phone.linked(own);
      await phone.refresh();
      expect(phone.due, isTrue);
      expect(phone.state, Notices.off);
      expect(system.did, isNot(contains('start')));
      expect(system.did, isNot(contains('ask')));
      expect(calls, isEmpty);
    });

    test('Android $version tells the token once allowed, and once', () async {
      final system = _System(asks: asks);
      final phone = push(system);
      await phone.linked(own);
      system.did.clear();
      await phone.turn(true);
      await phone.linked(own);
      expect(system.did, [if (asks) 'ask', 'start', 'start']);
      expect(phone.state, Notices.on);
      expect(phone.due, isFalse);
      expect(calls, [given]);
    });

    test('Android $version turned off drops the token at both', () async {
      final system = _System(asks: asks);
      final phone = push(system);
      await phone.linked(own);
      await phone.turn(true);
      system.did.clear();
      await phone.turn(false);
      await phone.linked(own);
      expect(system.did, ['stop', 'stop']);
      expect(phone.state, Notices.off);
      expect(phone.due, isFalse, reason: 'not asked again');
      expect(calls.skip(1), ['DELETE $path']);
    });
  }

  test('a prompt refused leaves the settings to turn them on', () async {
    final system = _System(allows: false);
    final phone = push(system);
    await phone.linked(own);
    await phone.turn(true);
    expect(phone.state, Notices.blocked);
    expect(phone.due, isFalse);
    expect(system.did, isNot(contains('start')));
    await phone.openSettings();
    expect(system.did.last, 'settings');
    // Turned on there, and back in the app.
    system.state = 'allowed';
    await phone.refresh();
    expect(phone.state, Notices.on);
    expect(calls, ['DELETE $path', given]);
  });

  test('turned off in the settings, the token goes', () async {
    final system = _System(asks: false);
    final phone = push(system);
    await phone.linked(own);
    await phone.turn(true);
    system.state = 'off';
    await phone.refresh();
    expect(phone.state, Notices.blocked);
    expect(system.did.last, 'stop');
    expect(calls.last, 'DELETE $path');
  });

  for (final (before, after) in [
    (PushChoice.on, null),
    (PushChoice.asked, null),
    (PushChoice.off, PushChoice.off),
  ]) {
    test('signed out, “${before.name}” is kept as ${after?.name}', () async {
      final phone = push(_System());
      kept = before;
      await phone.out();
      expect(kept, before, reason: 'in no list is not signed out');
      await phone.out(signedOut: true);
      expect(kept, after);
    });
  }

  test('signed out, the token is deleted and told anew after', () async {
    final system = _System();
    final phone = push(system);
    await phone.linked(own);
    await phone.turn(true);
    system.did.clear();
    await phone.out();
    expect(phone.state, isNull);
    await phone.linked(own);
    expect(system.did, ['stop', 'start']);
    expect(calls, [given, given]);
  });

  test('a token garam did not take is told again', () async {
    final system = _System(asks: false);
    final phone = push(system);
    await phone.linked(own);
    status = 500;
    await phone.turn(true);
    status = 204;
    await phone.linked(own);
    expect(calls, [given, given]);
  });
}
