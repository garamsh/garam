/// A phone in a list, a new PC and garam between them.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:garam_mobile/devices/adding.dart';
import 'package:garam_mobile/devices/devices_port.dart'
    show AddAsk, AddScan, AddShow, DeviceKind;
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

const account = 'grn:example/iam/user/1000';
const wall = 1800000000000;

Device _device(
  SoftwareKey identity,
  SoftwareKey approval,
  Signed keys,
  Kind kind,
  String name, [
  Role? role,
]) => Device(
  approvalKey: kind == Kind.browser
      ? null
      : ApprovalKey.p256(approval.publicKey),
  identityKey: identity.publicKey,
  keyDocument: keys,
  kind: kind,
  name: name,
  role: role ?? (kind == Kind.pc ? Role.both : Role.viewer),
  suites: kind == Kind.pc ? const [1, 2] : const [1],
);

Future<Device> madeDevice(
  SoftwareKey identity,
  SoftwareKey approval,
  Kind kind,
  String name, [
  Role? role,
]) async {
  final unsigned = _device(
    identity,
    approval,
    Signed(Uint8List(0), Uint8List(0)),
    kind,
    name,
    role,
  );
  return _device(
    identity,
    approval,
    await KeyDocument(
      account: account,
      at: wall,
      device: unsigned.id,
      keys: [
        ReceivingKey(
          key: newAgreementKey().publicKey,
          number: 1,
          suites: const [1],
        ),
        if (kind == Kind.pc)
          ReceivingKey(
            key: SoftwareKey().publicKey,
            number: 2,
            suites: const [2],
          ),
      ],
      sequence: 1,
    ).sign(identity),
    kind,
    name,
    role,
  );
}

/// The approval key as the phone has it, which the person may turn back
/// from.
class WorldApproval implements SigningKey {
  WorldApproval(this.key);

  final SoftwareKey key;
  var refuses = false;

  /// Run while the prompt is up.
  void Function()? asking;

  @override
  Uint8List get publicKey => key.publicKey;

  @override
  Future<Uint8List> sign(Uint8List message) async {
    asking?.call();
    if (refuses) throw const KeyRefused(KeyRefusal.cancelled);
    return key.sign(message);
  }
}

class WorldKeys implements AllowingKeys {
  final own = SoftwareKey();
  late final held = WorldApproval(SoftwareKey());
  String? reason;

  @override
  Future<SigningKey> identity(String account) async => own;

  /// Run as the key is taken, before the prompt.
  void Function()? taking;

  @override
  Future<SigningKey> approval(String account, String shown) async {
    reason = shown;
    taking?.call();
    return held;
  }
}

/// What garam does with the entries it is given.
enum Answers { kept, lost, refused }

class WorldStore implements ListStore {
  KeptList? kept;
  String? named;

  Pending? beginning;
  @override
  Future<Pending?> pending() async => beginning;
  @override
  Future<void> keepPending(Pending? pending) async => beginning = pending;

  @override
  Future<KeptList?> read() async => kept;
  @override
  Future<void> write(KeptList list) async => kept = list;
  @override
  Future<void> clear() async => kept = named = null;
  @override
  Future<String?> confirmed() async => named;
  @override
  Future<void> confirm(String account) async => named = account;
  @override
  Future<void> unconfirm() async => named = null;
}

/// The phone, a list it is in, a new PC and garam between them.
class WorldTries implements TriesStore {
  Map<String, Object?>? kept;

  /// Set, a write is not done until it completes.
  Completer<void>? writing;

  @override
  Future<Tries> read() async => switch (kept) {
    null => Tries(),
    final kept => Tries.read(kept),
  };

  @override
  Future<void> write(Tries tries) async {
    await writing?.future;
    kept = tries.json;
  }
}

class World {
  final store = WorldStore();
  final tries = WorldTries();

  /// The way the open approval says it goes.
  String? openWay;

  /// The browser that connects by numbers, its commitment, and the number
  /// it shows once it has the phone's offer.
  NewNumbers? browser;
  Hash? commitment;
  Signed? browserOffer;
  NewTyping? browserTyping;
  String? browserShows;

  /// The browser begins its half of the open approval.
  Future<void> browses() async {
    final identity = SoftwareKey();
    final device = await madeDevice(
      identity,
      SoftwareKey(),
      Kind.browser,
      'Chrome',
    );
    final begun = await AsNew(
      account: account,
      device: device,
      identity: identity,
    ).beginNumbers(RandomId.read(open!), moment(), Tries());
    browser = begun.next;
    commitment = begun.commitment;
  }

  void _browserAnswers() {
    final given = parts['listed-offer'] as Map<String, Object?>?;
    if (browser == null || browserShows != null || given == null) return;
    final answer = browser!.offer(Signed.of(given['document']), moment());
    browserOffer = answer.own;
    browserShows = answer.first;
    browserTyping = answer.next;
  }

  /// Whether the list can be followed.
  var reached = true;

  /// Run as the list is followed.
  void Function()? following;

  /// Run as an entry comes to garam, which answers by what [answers] says.
  void Function()? appending;

  /// What garam does with an entry: keeps it and says so, keeps it and
  /// says nothing, or neither.
  var answers = Answers.kept;
  final keys = WorldKeys();
  late DeviceList list;
  late Device self;
  Standing standing = Standing.latest;

  /// How long the phone has been on.
  var running = Duration.zero;

  String? open;

  /// The kind the open approval says it adds.
  String? openAdds;
  final parts = <String, Object?>{};
  final asked = <String>[];
  Signed? appended;
  var followed = 0;

  /// The answers the requests starting so get first.
  final fails = <String, int>{};

  /// The devices garam says are connected.
  final online = <Hash>{};

  /// Set, the new PC gives its offer only after this many looks.
  var late = 0;
  NewShowing? showing;
  Signed? shown;

  Future<void> start() async {
    self = await madeDevice(keys.own, keys.held.key, Kind.phone, '휴대폰');
    list = await DeviceList.begin(account, wall, self, keys.held.key);
    keep();
  }

  /// Writes down the list as the phone has it.
  void keep() {
    store
      ..kept = (
        account: list.account,
        own: self.id,
        entries: list.entries,
        leavings: const [],
        forked: false,
      )
      ..named = list.account;
  }

  Moment moment() => Moment(wall: wall, running: running);

  /// The new device finds the approval and shows its code.
  Future<String> show([
    String name = '새 PC',
    Role? role,
    Kind kind = Kind.pc,
  ]) async {
    final identity = SoftwareKey();
    final device = await madeDevice(identity, SoftwareKey(), kind, name, role);
    final answer = await AsNew(
      account: account,
      device: device,
      identity: identity,
    ).showCode(RandomId.read(open!), moment());
    shown = answer.own;
    showing = answer.next;
    return answer.next.code;
  }

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    asked.add('$method $path');
    for (final of in fails.keys) {
      if ('$method $path'.startsWith(of) && fails[of]! > 0) {
        fails[of] = fails[of]! - 1;
        return (503, <String, Object?>{});
      }
    }
    if (method == 'POST' && path == '/v1/me/remote/approvals') {
      final begun = body! as Map<String, Object?>;
      open = begun['approval']! as String;
      openAdds = begun['adds']! as String;
      openWay = begun['way']! as String;
      return (201, <String, Object?>{});
    }
    if (method == 'GET' && path == '/v1/me/remote/approvals') {
      _browserAnswers();
      return (
        200,
        <String, Object?>{
          'approval': open,
          if (shown != null && late-- <= 0) 'newOffer': shown!.json,
          'commitment': ?commitment?.text,
          'newOffer': ?(browserOffer?.json ?? scannedOffer),
          'proof': ?scannedProof,
        },
      );
    }
    if (method == 'GET' && path.startsWith('/v1/me/remote/devices')) {
      return (
        200,
        <String, Object?>{
          'devices': [
            for (final device in list.devices)
              {
                'device': device.id.text,
                'connected': online.contains(device.id),
              },
          ],
          'nextPageToken': '',
        },
      );
    }
    if (method == 'PUT' && refusesParts) {
      return (409, <String, Object?>{});
    }
    if (method == 'PUT') {
      parts[path.split('/').last] = body;
      return (200, <String, Object?>{});
    }
    if (method == 'DELETE') {
      open = null;
      return (204, <String, Object?>{});
    }
    if (method == 'POST' && path.endsWith('/entries')) {
      appending?.call();
      final entry = Signed.of(body);
      if (answers != Answers.refused) {
        // The same bytes sent again are answered as before.
        if (!list.entries.any((e) => listEquals(e.document, entry.document))) {
          list.take(entry);
          keep();
        }
        appended = entry;
      }
      return answers == Answers.kept
          ? (201, <String, Object?>{})
          : (503, <String, Object?>{});
    }
    return (404, <String, Object?>{});
  }

  Future<Followed?> follow() async {
    followed++;
    following?.call();
    if (!reached) throw const RelayRefused(503);
    return (list: list, own: self.id, standing: standing);
  }

  /// Allows a new PC, or a device of [kind], and answers it.
  Future<Device> added([
    String name = '새 PC',
    DeviceKind made = DeviceKind.computer,
  ]) async {
    final AddAsk ask;
    if (made == DeviceKind.phone) {
      final show = await shows();
      await scan(show.code, name);
      ask = await show.scanned();
    } else {
      final scan = await begin(made);
      final code = await show(name, null, switch (made) {
        DeviceKind.computer => Kind.pc,
        _ => Kind.browser,
      });
      ask = await scan.read(code);
    }
    await ask.allow();
    return list.devices.last;
  }

  Adding adding() => Adding(
    relay: Relay(call),
    store: store,
    follow: follow,
    keys: keys,
    tries: tries,
    now: () async => moment(),
    reason: (name) => '$name 허용합니다',
    timer: (_, over) => Timer(Duration.zero, over),
  );

  Future<AddScan> begin([DeviceKind kind = DeviceKind.computer]) =>
      adding().scan(kind: kind, scanner: (_) => const SizedBox.shrink());

  Future<AddShow> shows() => adding().show();

  /// The offer and proof of the new phone that scanned [code], as garam
  /// then has them.
  Object? scannedOffer;
  var refusesParts = false;
  String? scannedProof;

  Future<void> scan(
    String code, [
    String name = '새 휴대폰',
    Kind kind = Kind.phone,
  ]) async {
    final identity = SoftwareKey();
    final device = await madeDevice(identity, SoftwareKey(), kind, name);
    final scanned = AsNew(
      account: account,
      device: device,
      identity: identity,
    ).scan(code, moment());
    final answer = await scanned.offer(
      Signed.of((parts['listed-offer']! as Map<String, Object?>)['document']),
      moment(),
    );
    scannedOffer = answer.own.json;
    scannedProof = answer.proof.text;
  }
}
