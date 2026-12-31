/// The account's devices as this phone knows them: names and kinds from the
/// list it took, from garam only which are connected, and from each PC which
/// entries it said it acts by.
library;

import 'dart:async';
import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:garam_remote/garam_remote.dart' as remote;

import 'adding.dart';
import 'devices_port.dart';
import 'kept_list.dart';
import 'phone_keys.dart';
import 'relay.dart';

/// How often a list that is looked at is read again.
const devicesRefresh = Duration(seconds: 10);

class PhoneDevices implements DevicesPort {
  PhoneDevices({
    required this.relay,
    required this.store,
    required this.follow,
    required this.keys,
    required this.now,
    required this.addReason,
    required this.removeReason,
    required this.camera,
    required this.confirms,
    required this.tries,
    this.timer = Timer.periodic,
  });

  final Relay relay;
  final ListStore store;

  /// As [ListFollower.follow].
  final Future<Followed?> Function() follow;
  final AllowingKeys keys;
  final Future<remote.Moment> Function() now;

  /// What the phone's own check says it is asked for.
  final String Function(String name) addReason, removeReason;

  /// The camera's view that takes a new device's code.
  final Widget Function(ValueChanged<String>) camera;

  /// The entries that the PC of that ID said it acts by.
  final Future<List<remote.Hash>> Function(remote.Hash host) confirms;
  final Timer Function(Duration, void Function(Timer)) timer;
  final TriesStore tries;

  final _changed = StreamController<void>.broadcast();

  @override
  Stream<Devices> watch() {
    final out = StreamController<Devices>();
    Timer? every;
    StreamSubscription<void>? changes;
    var reading = false;
    var again = false;
    Future<void> read() async {
      // One at a time; what changes meanwhile is read after.
      if (reading) {
        again = true;
        return;
      }
      reading = true;
      do {
        again = false;
        try {
          final devices = await _devices();
          if (!out.isClosed) out.add(devices);
        } on Exception catch (error) {
          debugPrint('devices not read: ${error.runtimeType}');
        }
      } while (again && !out.isClosed);
      reading = false;
    }

    out.onListen = () {
      changes = _changed.stream.listen((_) => unawaited(read()));
      every = timer(devicesRefresh, (_) => unawaited(read()));
      unawaited(read());
    };
    out.onCancel = () async {
      every?.cancel();
      await changes?.cancel();
      unawaited(out.close());
    };
    return out.stream;
  }

  Future<Devices> _devices() async {
    const nothing = (devices: <Device>[], state: ListState.latest);
    Followed? followed;
    var reached = true;
    try {
      followed = await follow();
    } on Exception catch (error) {
      // What was taken before is shown where garam is not reached, and
      // only to the account that garam last named in this session.
      debugPrint('list not taken: ${error.runtimeType}');
      reached = false;
      final kept = await store.read();
      if (kept != null && kept.account == await store.confirmed()) {
        followed = (
          list: remote.DeviceList.read(
            kept.account,
            kept.entries,
            kept.leavings,
          ),
          own: kept.own,
          standing: kept.forked ? Standing.forked : Standing.behind,
        );
      }
    }
    // Another account's list, or one garam no longer has, is not shown.
    if (followed == null) return nothing;
    final ListState state;
    switch (followed.standing) {
      case Standing.latest:
        state = ListState.latest;
      case Standing.behind:
        state = ListState.behind;
      case Standing.forked:
        state = ListState.forked;
      case Standing.otherList:
        return (
          devices: [
            for (final device in devicesOf(
              followed.list,
              followed.own,
              const {},
              const {},
            ))
              if (device.isThis) device,
          ],
          state: ListState.other,
        );
      case Standing.otherAccount || Standing.off:
        return nothing;
    }
    var connected = const <String>{};
    if (reached) {
      try {
        connected = await relay.connected();
      } on Exception catch (error) {
        debugPrint('connections not read: ${error.runtimeType}');
      }
    }
    final confirmed = <String, Set<remote.Hash>>{};
    for (final device in followed.list.devices) {
      if (device.role == remote.Role.viewer) continue;
      try {
        confirmed[device.id.text] = {...await confirms(device.id)};
      } on Exception catch (error) {
        // It is still waited for.
        debugPrint('confirmations not read: ${error.runtimeType}');
      }
    }
    return (
      devices: devicesOf(followed.list, followed.own, connected, confirmed),
      state: state,
    );
  }

  Future<Followed> _latest() async {
    final followed = await follow();
    if (followed == null || followed.standing != Standing.latest) {
      throw const AddRefused('list');
    }
    return followed;
  }

  /// Signs the removal, which asks for the person, and gives it to garam.
  /// Turning back from that leaves the device.
  @override
  Future<void> remove(String id) async {
    final followed = await _latest();
    final list = followed.list;
    final device = remote.Hash.read(id);
    if (device == followed.own || list.device(device) == null) {
      throw const AddRefused('device');
    }
    final key = await keys.approval(
      list.account,
      removeReason(list.device(device)!.name),
    );
    final remote.Signed entry;
    try {
      entry = await list.signRemove(
        device,
        (await now()).wall,
        followed.own,
        key,
      );
    } on KeyRefused catch (refused) {
      if (refused.why == KeyRefusal.cancelled) return;
      rethrow;
    }
    // Signed out at the prompt, nothing is sent.
    if ((await store.read())?.account != list.account) {
      throw const AddRefused('list');
    }
    try {
      await giveEntry(
        follow: follow,
        store: store,
        entry: entry,
        give: () => relay.append(list.id, entry),
      );
    } finally {
      _changed.add(null);
    }
  }

  @override
  Future<AddStart> add(DeviceKind kind) async {
    final adding = _adding();
    return kind == DeviceKind.phone
        ? adding.show()
        : adding.scan(kind: kind, scanner: camera);
  }

  @override
  Future<AddNumbers> addByNumbers() => _adding().numbers();

  Adding _adding() => Adding(
    relay: relay,
    store: store,
    follow: follow,
    keys: keys,
    now: now,
    reason: addReason,
    tries: tries,
  );
}

/// The devices of [list], this phone's being [own], and after them those
/// taken away since this phone joined that a PC has yet to confirm.
List<Device> devicesOf(
  remote.DeviceList list,
  remote.Hash own,
  Set<String> connected,
  Map<String, Set<remote.Hash>> confirmed,
) {
  final added = <String, ({remote.Device device, int at, int place})>{};
  final gone = <({String id, int place, String signer, remote.Hash hash})>[];
  var joined = false;
  for (final (place, entry) in list.entries.indexed) {
    final json =
        jsonDecode(utf8.decode(entry.document)) as Map<String, Object?>;
    if (json['op'] == 'add') {
      final device = remote.Device.of(json['device']);
      added[device.id.text] = (
        device: device,
        at: json['at']! as int,
        place: place,
      );
      if (device.id == own) joined = true;
    } else if (joined) {
      gone.add((
        id: json['device']! as String,
        place: place,
        signer: json['signer']! as String,
        hash: list.hashOf(place),
      ));
    }
  }
  bool hosts(remote.Device device) => device.role != remote.Role.viewer;
  Device shown(remote.Device device, {List<String> awaiting = const []}) =>
      Device(
        id: device.id.text,
        name: device.name,
        kind: switch (device.kind) {
          remote.Kind.phone => DeviceKind.phone,
          remote.Kind.browser => DeviceKind.browser,
          _ => DeviceKind.computer,
        },
        isThis: device.id == own,
        hostsBots: hosts(device),
        connected: connected.contains(device.id.text),
        linkedAt: DateTime.fromMillisecondsSinceEpoch(
          added[device.id.text]!.at,
        ),
        awaiting: awaiting,
      );
  // A PC that was added since never knew the device, and the one that
  // signed its removal knows.
  List<String> awaited(int removed, String signer, remote.Hash entry) => [
    for (final device in list.devices.where(hosts))
      if (added[device.id.text]!.place < removed &&
          device.id.text != signer &&
          !(confirmed[device.id.text]?.contains(entry) ?? false))
        device.name,
  ];
  return [
    for (final device in list.devices) shown(device),
    for (final one in gone)
      if (awaited(one.place, one.signer, one.hash) case final awaiting
          when awaiting.isNotEmpty)
        shown(added[one.id]!.device, awaiting: awaiting),
  ];
}
