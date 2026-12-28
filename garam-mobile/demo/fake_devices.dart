import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:garam_mobile/devices/devices_port.dart';

import 'fake_host.dart';

/// Devices made up: this phone, the PC with the bots and a notebook.
class FakeDevices implements DevicesPort, AddScan {
  FakeDevices({DateTime? now, this.reads = true, this.allows = true}) {
    _list = [
      const Device(
        id: 'phone',
        name: '샘의 iPhone',
        kind: DeviceKind.phone,
        isThis: true,
      ),
      const Device(
        id: 'pc',
        name: '샘의 PC',
        kind: DeviceKind.computer,
        hostsBots: true,
        connected: true,
      ),
      Device(
        id: 'notebook',
        name: '샘의 노트북',
        kind: DeviceKind.computer,
        linkedAt: (now ?? demoNow).subtract(const Duration(days: 1)),
      ),
    ];
  }

  late List<Device> _list;

  /// Turns the third device into one of [kind].
  set kindOfNotebook(DeviceKind kind) => _list = [
    for (final device in _list)
      if (device.id != 'notebook')
        device
      else
        Device(
          id: device.id,
          name: device.name,
          kind: kind,
          linkedAt: device.linkedAt,
        ),
  ];
  final _changes = StreamController<List<Device>>.broadcast();

  /// Whether the code is read, whether the person passes the phone's
  /// check, and whether taking a device away gets through.
  bool reads;
  bool? allows;
  var removes = true;

  /// Set, allowing answers only once this does.
  Future<bool>? held;
  var state = ListState.latest;

  /// Whether the outcome of a change is read at once, and what a later look
  /// finds, null for still nothing.
  var known = true;
  bool? later;

  ResultUnknown get _unknown {
    Future<bool> check() async => later ?? (throw ResultUnknown(check));
    return ResultUnknown(check);
  }

  /// What was asked, so a test reads it; each says [demoMarker].
  /// What the PC that asks is: one that only chats, as drawn.
  var newBots = false;
  var newSees = true;

  final asked = <String>[];

  /// How many approvals were begun and then ended with nothing allowed.
  var cancelled = 0;

  /// Hands the camera a code.
  ValueChanged<String>? see;

  @override
  Stream<Devices> watch() async* {
    yield (devices: _list, state: state);
    yield* _changes.stream.map((list) => (devices: list, state: state));
  }

  @override
  Future<void> remove(String id) async {
    asked.add('$demoMarker remove $id');
    if (!removes) throw const FormatException('not reached');
    if (!known) throw _unknown;
    _list = [
      for (final device in _list)
        if (device.id != id)
          device
        else
          Device(
            id: id,
            name: device.name,
            kind: device.kind,
            awaiting: const ['샘의 PC'],
          ),
    ];
    _changes.add(_list);
  }

  /// What was last chosen to be added.
  var adding = DeviceKind.computer;

  @override
  Future<AddScan> add(DeviceKind kind) async {
    asked.add('$demoMarker add ${kind.name}');
    adding = kind;
    return this;
  }

  @override
  Future<void> cancel() async => cancelled++;

  @override
  Widget scanner(ValueChanged<String> onCode) {
    see = onCode;
    return const SizedBox.expand();
  }

  @override
  Future<AddAsk> read(String code) async {
    asked.add('$demoMarker read $code');
    if (!reads) throw const FormatException('no code of garam');
    return _FakeAsk(this);
  }
}

class _FakeAsk implements AddAsk {
  _FakeAsk(this.devices);

  final FakeDevices devices;

  @override
  DeviceKind get kind => devices.adding;

  @override
  String get name => switch (kind) {
    DeviceKind.phone => '샘의 새 휴대폰',
    DeviceKind.computer => '샘의 사무실 PC',
    DeviceKind.browser => 'Chrome, macOS',
  };

  @override
  bool get hostsBots => devices.newBots;

  @override
  bool get seesChats => devices.newSees;

  /// Null [FakeDevices.allows] stands for an approval that fails.
  @override
  Future<bool> allow() async {
    devices.asked.add('$demoMarker allow');
    final allows = devices.allows;
    if (devices.held case final held?) return held;
    if (allows == null) throw const FormatException('not reached');
    if (!devices.known) throw devices._unknown;
    return allows;
  }
}
