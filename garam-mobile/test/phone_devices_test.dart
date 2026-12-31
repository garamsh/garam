import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/adding.dart';
import 'package:garam_mobile/devices/devices_port.dart'
    show Device, DeviceKind, Devices, ListState, ResultUnknown;
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/phone_devices.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart' as remote;

import 'device_world.dart';

void main() {
  late World world;
  late remote.Device pc;

  setUp(() async {
    await (world = World()).start();
    // A PC that was added after this phone.
    pc = await world.added();
    world.appended = null;
  });

  /// What each PC has said it acts by.
  late Map<remote.Hash, List<remote.Hash>> said;
  Object? unread;
  setUp(() {
    said = {};
    unread = null;
  });

  PhoneDevices devices() => PhoneDevices(
    tries: world.tries,
    relay: Relay(world.call),
    store: world.store,
    follow: world.follow,
    keys: world.keys,
    now: () async => world.moment(),
    addReason: (name) => '$name 더합니다',
    removeReason: (name) => '$name 뺍니다',
    camera: (_) => const SizedBox.shrink(),
    confirms: (host) async {
      if (unread case final Exception error) throw error;
      return said[host] ?? const [];
    },
  );

  Future<Devices> watched() => devices().watch().first;
  Future<List<Device>> seen() async => (await watched()).devices;

  test('the list names each device and says which are connected', () async {
    world.online.add(pc.id);

    final list = await seen();

    expect([for (final one in list) one.name], ['휴대폰', '새 PC']);
    expect(list.first.isThis, isTrue);
    expect(list.first.hostsBots, isFalse);
    expect(list.last.hostsBots, isTrue);
    expect(list.last.connected, isTrue);
    expect(list.first.connected, isFalse);
  });

  test('each device is listed as the kind it is', () async {
    await world.added('Chrome, macOS', DeviceKind.browser);
    await world.added('새 휴대폰', DeviceKind.phone);

    final list = await seen();

    expect(
      [for (final one in list) one.kind],
      [
        DeviceKind.phone,
        DeviceKind.computer,
        DeviceKind.browser,
        DeviceKind.phone,
      ],
    );
    expect(list[2].hostsBots, isFalse);
  });

  test('what was taken is shown where garam is not reached', () async {
    world.reached = false;

    final list = await seen();

    expect(list, hasLength(2));
    expect(list.last.connected, isFalse);
  });

  test('beside another list this phone alone is shown', () async {
    world.standing = Standing.otherList;

    final devices = await watched();

    expect(devices.state, ListState.other);
    expect(devices.devices.single.isThis, isTrue);
  });

  for (final standing in [Standing.otherAccount, Standing.off]) {
    test('a list that stands ${standing.name} shows nothing', () async {
      world.standing = standing;

      expect(await seen(), isEmpty);
    });
  }

  test('a removal is signed by the approval key and given to garam', () async {
    await devices().remove(pc.id.text);

    // The system's prompt says which device is taken away.
    expect(world.keys.reason, '${pc.name} 뺍니다');
    expect(world.list.device(pc.id), isNull);
  });

  test('turning back from the phone\'s check removes nothing', () async {
    world.keys.held.refuses = true;

    await devices().remove(pc.id.text);

    expect(world.appended, isNull);
  });

  test('a list that parted removes nothing', () async {
    world.standing = Standing.behind;

    await expectLater(devices().remove(pc.id.text), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('this phone is not taken away from here', () async {
    await expectLater(
      devices().remove(world.self.id.text),
      throwsA(isA<AddRefused>()),
    );
    expect(world.appended, isNull);
  });

  test('a device taken away stays until the PCs there then heard', () async {
    final second = await world.added('거실 PC');

    await devices().remove(second.id.text);
    await world.added('나중 PC');

    final list = await seen();
    expect(
      [for (final one in list) one.name],
      ['휴대폰', '새 PC', '나중 PC', '거실 PC'],
    );
    // The one added since never knew it.
    expect(list.last.awaiting, ['새 PC']);
  });

  test('each PC that has yet to hear is named', () async {
    await world.added('거실 PC');
    final third = await world.added('서재 PC');

    await devices().remove(third.id.text);

    expect((await seen()).last.awaiting, ['새 PC', '거실 PC']);
  });

  test('a PC that acts by the removal is no longer waited for', () async {
    final second = await world.added('거실 PC');
    final third = await world.added('서재 PC');
    await devices().remove(third.id.text);
    final removal = (await world.follow())!.list.newest;

    said[pc.id] = [removal];
    expect((await seen()).last.awaiting, ['거실 PC']);

    said[second.id] = [removal];
    expect(
      [for (final one in await seen()) one.name],
      ['휴대폰', '새 PC', '거실 PC'],
    );
  });

  test(
    'a confirmation of another entry, or none read, is waited for',
    () async {
      final second = await world.added('거실 PC');
      final before = (await world.follow())!.list.newest;
      await devices().remove(second.id.text);

      said[pc.id] = [before];
      expect((await seen()).last.awaiting, ['새 PC']);

      unread = const FormatException();
      expect((await seen()).last.awaiting, ['새 PC']);
    },
  );

  test('one that no PC there then can know of is not listed', () async {
    await devices().remove(pc.id.text);
    await world.added('거실 PC');

    expect([for (final one in await seen()) one.name], ['휴대폰', '거실 PC']);
  });

  test('one taken away before this one joined is not listed', () async {
    await world.added('거실 PC');
    await devices().remove(pc.id.text);
    final later = await world.added('서재 PC');

    final list = devicesOf(world.list, later.id, const {}, const {});
    expect([for (final one in list) one.name], ['휴대폰', '거실 PC', '서재 PC']);
  });

  test('another account is shown nothing where garam is not reached', () async {
    world.reached = false;
    world.store.named = 'grn:example/iam/user/2';

    expect(await seen(), isEmpty);
  });

  test('an account that is not known is shown nothing', () async {
    world.reached = false;
    await world.store.unconfirm();

    expect(await seen(), isEmpty);
  });

  test('the list says where it stands', () async {
    expect((await watched()).state, ListState.latest);
    world.standing = Standing.behind;
    expect((await watched()).state, ListState.behind);
    world.standing = Standing.forked;
    expect((await watched()).state, ListState.forked);

    world.reached = false;
    expect((await watched()).state, ListState.behind);
    final kept = world.store.kept!;
    world.store.kept = (
      account: kept.account,
      own: kept.own,
      entries: kept.entries,
      leavings: kept.leavings,
      forked: true,
    );
    expect((await watched()).state, ListState.forked);
  });

  test('a removal that garam kept counts where its answer is lost', () async {
    world.answers = Answers.lost;

    await devices().remove(pc.id.text);

    expect(world.list.device(pc.id), isNull);
  });

  test('a removal that garam did not keep is said as failed', () async {
    world.answers = Answers.refused;

    await expectLater(
      devices().remove(pc.id.text),
      throwsA(isA<RelayRefused>()),
    );
  });

  test('a removal whose list is not read is said as unknown', () async {
    world.answers = Answers.refused;
    world.appending = () => world.standing = Standing.behind;

    await expectLater(
      devices().remove(pc.id.text),
      throwsA(isA<ResultUnknown>()),
    );
  });

  test('signing out at the prompt removes nothing', () async {
    world.keys.held.asking = () => unawaited(world.store.clear());

    await expectLater(devices().remove(pc.id.text), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });
}
