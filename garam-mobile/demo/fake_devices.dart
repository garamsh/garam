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
    Devices seen(List<Device> list) => (
      // Beside another list this phone alone is told.
      devices: state == ListState.other
          ? [...list.where((device) => device.isThis)]
          : list,
      state: state,
    );
    yield seen(_list);
    yield* _changes.stream.map(seen);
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
  Future<AddStart> add(DeviceKind kind) async {
    asked.add('$demoMarker add ${kind.name}');
    adding = kind;
    return kind == DeviceKind.phone ? _FakeShow(this) : this;
  }

  @override
  Future<void> cancel() async => cancelled++;

  /// The number the demo's browser shows; another one is wrong.
  static const browserNumber = '482913';

  /// Set, a typed number or a look at the approval is not answered until
  /// it completes.
  Completer<void>? typing;
  Completer<void>? looking;
  var looks = 0;

  /// Set, no number is taken.
  var blocked = false;

  @override
  Future<AddNumbers> addByNumbers() async {
    asked.add('$demoMarker add numbers');
    if (blocked) throw NumbersBlocked();
    adding = DeviceKind.browser;
    return _FakeNumbers(this);
  }

  /// How long a shown code still holds, and what comes of the scan.
  var remains = const Duration(minutes: 1, seconds: 52);
  var shown = Completer<AddAsk>();

  /// Set, the approval is over, as garam or the clock says.
  Exception? over;

  /// A new phone scans the shown code.
  void scanShown() => shown.complete(_FakeAsk(this));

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

class _FakeShow implements AddShow {
  _FakeShow(this.devices);

  final FakeDevices devices;

  @override
  String get code =>
      'RD1.AQICAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8gISIjJCUmJygpKissLS4v'
      'MDEyMzQ1Njc4OTo7PD0-P0BBQkNERUZHSElKS0xNTk9Q';

  @override
  Future<Duration> left() async => devices.remains;

  @override
  Future<AddAsk> scanned() {
    devices.asked.add('$demoMarker show');
    return devices.shown.future;
  }

  @override
  Future<void> cancel() async => devices.cancelled++;
}

class _FakeNumbers implements AddNumbers {
  _FakeNumbers(this.devices);

  final FakeDevices devices;

  @override
  Future<Duration> left() async => devices.remains;

  @override
  Future<void> check() async {
    devices.looks++;
    await devices.looking?.future;
    if (devices.over case final over?) throw over;
  }

  @override
  Future<({String number, AddAsk ask})> type(String number) async {
    devices.asked.add('$demoMarker type $number');
    await devices.typing?.future;
    if (devices.over case final over?) throw over;
    if (number != FakeDevices.browserNumber) throw WrongNumber();
    return (number: '706254', ask: _FakeAsk(devices));
  }

  @override
  Future<void> cancel() async => devices.cancelled++;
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

  @override
  Future<void> check() async {
    if (devices.over case final over?) throw over;
  }

  /// Null [FakeDevices.allows] stands for an approval that fails.
  @override
  Future<bool> allow() async {
    devices.asked.add('$demoMarker allow');
    final allows = devices.allows;
    if (devices.held case final held?) return held;
    if (devices.over case final over?) throw over;
    if (allows == null) throw const FormatException('not reached');
    if (!devices.known) throw devices._unknown;
    return allows;
  }
}
