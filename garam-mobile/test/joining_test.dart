import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/joining.dart';
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

const _account = 'grn:example/iam/user/1000';
const _wall = 1800000000000;

/// A listed or a new device: its keys and what it says of itself.
class _Device {
  _Device._(this.identity, this.approval, this.device);

  static Future<_Device> pc(String name) async {
    final identity = SoftwareKey();
    final approval = SoftwareKey();
    Device device(Signed keys) => Device(
      approvalKey: ApprovalKey.p256(approval.publicKey),
      identityKey: identity.publicKey,
      keyDocument: keys,
      kind: Kind.pc,
      name: name,
      role: Role.both,
      suites: const [1, 2],
    );
    final id = device(Signed(Uint8List(0), Uint8List(0))).id;
    final keys = await KeyDocument(
      account: _account,
      at: _wall,
      device: id,
      keys: [
        ReceivingKey(
          key: newAgreementKey().publicKey,
          number: 1,
          suites: const [1],
        ),
        ReceivingKey(
          key: SoftwareKey().publicKey,
          number: 2,
          suites: const [2],
        ),
      ],
      sequence: 1,
    ).sign(identity);
    return _Device._(identity, approval, device(keys));
  }

  final SoftwareKey identity, approval;
  final Device device;
}

/// A PC with a list of its own, which shows a code and adds who scans it,
/// as the specification's package has a listed device do it.
class _Pc {
  _Pc._(this.list, this.self, this.showing) : listedOffer = showing.own;

  static Future<_Pc> start() async {
    final self = await _Device.pc('작업실 노트북');
    final list = await DeviceList.begin(
      _account,
      _wall,
      self.device,
      self.approval,
    );
    return _Pc._(list, self, await _show(list, self, Kind.phone));
  }

  static Future<({Signed own, ListedShowing next})> _show(
    DeviceList list,
    _Device by,
    Kind adds,
  ) => AsListed(
    list: list,
    device: by.device,
    identity: by.identity,
    adds: adds,
  ).showCode(_moment());

  final DeviceList list;
  final _Device self;
  ({Signed own, ListedShowing next}) showing;
  Signed listedOffer;

  Future<void> _add(
    ({Signed own, ListedShowing next}) shown,
    _Device by,
    Signed offer,
    Hash proof,
  ) async {
    final newcomer = shown.next.offer(offer, proof, _moment());
    list.take(await list.signAdd(newcomer, _moment(), by.approval));
  }

  /// Adds the phone whose offer and proof came.
  Future<void> allow(Signed offer, Hash proof) =>
      _add(showing, self, offer, proof);

  /// Adds [other] as a PC would be, then shows the phone a new code.
  Future<_Device> withAnother() async {
    final other = await _Device.pc('거실 PC');
    final shown = await _show(list, self, Kind.pc);
    final answer = await AsNew(
      account: _account,
      device: other.device,
      identity: other.identity,
    ).scan(shown.next.code, _moment()).offer(shown.own, _moment());
    await _add(shown, self, answer.own, answer.proof);
    showing = await _show(list, self, Kind.phone);
    listedOffer = showing.own;
    return other;
  }

  /// Has [other] add the phone, which made its offer to this PC.
  Future<void> addBy(_Device other, Signed offer, SigningKey phone) async {
    final document =
        jsonDecode(utf8.decode(offer.document)) as Map<String, Object?>;
    final shown = await _show(list, other, Kind.phone);
    final answer = await AsNew(
      account: _account,
      device: Device.of(document['device']),
      identity: phone,
    ).scan(shown.next.code, _moment()).offer(shown.own, _moment());
    await _add(shown, other, answer.own, answer.proof);
  }
}

Moment _moment([Duration running = Duration.zero]) =>
    Moment(wall: _wall, running: running);

/// garam with one open approval, telling [pc] once both parts are in.
class _Garam {
  _Garam(this.pc);

  final _Pc pc;
  bool open = true;
  bool allows = true;

  /// Set, the addition is signed by another PC than the one that showed
  /// the code.
  Future<void> Function(Signed offer)? instead;

  /// The asks of where the list stands that get no answer.
  var drops = 0;

  /// Waited on before the entries are answered.
  Future<void>? gate;
  final parts = <String, Map<String, Object?>>{};
  final asked = <String>[];

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    asked.add('$method $path');
    final uri = Uri.parse(path);
    if (uri.path == '/v1/me/remote' && parts.length == 2 && drops > 0) {
      drops--;
      throw const SocketException('dropped');
    }
    switch ((method, uri.path)) {
      case ('GET', '/v1/me/remote'):
        return (
          200,
          <String, Object?>{
            'account': _account,
            'session': 'session-1',
            'list': {
              'id': pc.list.id.text,
              'hash': pc.list.newest.text,
              'sequence': pc.list.sequence,
            },
          },
        );
      case ('GET', '/v1/me/remote/approvals'):
        if (!open) return (404, <String, Object?>{});
        return (
          200,
          <String, Object?>{
            'approval': 'approval-1',
            'listedOffer': pc.listedOffer.json,
          },
        );
      case ('PUT', final part) when part.contains('/parts/'):
        parts[part.split('/').last] = body! as Map<String, Object?>;
        if (parts.length == 2 && instead != null) {
          await instead!(Signed.of(parts['new-offer']!['document']));
        } else if (allows && parts.length == 2) {
          await pc.allow(
            Signed.of(parts['new-offer']!['document']),
            Hash.read(parts['proof']!['value']),
          );
        }
        return (200, <String, Object?>{});
      case ('DELETE', _):
        open = false;
        return (204, <String, Object?>{});
      default:
        await gate;
        return (
          200,
          <String, Object?>{
            'entries': [for (final entry in pc.list.entries) entry.json],
          },
        );
    }
  }
}

class _Keys implements JoiningKeys {
  final made = <String>[];
  SoftwareKey identity = SoftwareKey();
  final destroyed = <String>[];

  @override
  Future<NewKeys> make(String account) async {
    made.add(account);
    return (
      identity: identity = SoftwareKey(),
      approval: SoftwareKey().publicKey,
      receiving: newAgreementKey().publicKey,
    );
  }

  @override
  Future<void> destroy(String account) async => destroyed.add(account);
}

class _Store implements ListStore {
  KeptList? kept;

  @override
  Future<KeptList?> read() async => kept;

  @override
  Future<void> write(KeptList list) async => kept = list;

  @override
  Future<void> clear() async => kept = null;
}

KeptList _keptOf(_Pc pc) => (
  account: _account,
  own: Hash.random(),
  entries: pc.list.entries,
  leavings: const [],
  forked: false,
);

void main() {
  late _Pc pc;
  late _Garam garam;
  late _Keys keys;
  late _Store store;
  late Duration running;

  Joining joining() => Joining(
    relay: Relay(garam.call),
    store: store,
    keys: keys,
    name: '휴대폰',
    now: () async => _moment(running),
    pause: Duration.zero,
  );

  setUp(() async {
    pc = await _Pc.start();
    garam = _Garam(pc);
    keys = _Keys();
    store = _Store();
    running = Duration.zero;
  });

  test('a scanned code names the PC and gives garam nothing yet', () async {
    final ask = await joining().read(pc.showing.next.code);

    expect(ask.pcName, '작업실 노트북');
    expect(garam.parts, isEmpty);
    expect(store.kept, isNull);
  });

  test('connecting joins the list and keeps it', () async {
    final ask = await joining().read(pc.showing.next.code);

    await ask.connect();

    expect(store.kept!.account, _account);
    expect(store.kept!.entries, hasLength(2));
    expect(pc.list.device(store.kept!.own)!.name, '휴대폰');
    expect(keys.destroyed, isEmpty);
  });

  test('a PC that never allows it ends the approval and the keys', () async {
    garam.allows = false;
    final ask = await joining().read(pc.showing.next.code);
    running = approvalLasts;

    await expectLater(ask.connect(), throwsA(isA<JoinRefused>()));

    expect(store.kept, isNull);
    expect(keys.destroyed, [_account]);
    expect(garam.open, isFalse);
  });

  test('a code of another approval is refused', () async {
    final other = await _Pc.start();

    await expectLater(
      joining().read(other.showing.next.code),
      throwsA(isA<Refusal>()),
    );

    expect(keys.destroyed, [_account]);
    expect(garam.parts, isEmpty);
  });

  test('a phone in a list makes no new keys', () async {
    store.kept = _keptOf(pc);

    await expectLater(
      joining().read(pc.showing.next.code),
      throwsA(isA<JoinRefused>()),
    );

    expect(keys.made, isEmpty);
  });

  test('a list begun anew is joined in the old one\'s place', () async {
    store.kept = _keptOf(await _Pc.start());

    await (await joining().read(pc.showing.next.code)).connect();

    expect(store.kept!.entries.first.document, pc.list.entries.first.document);
  });

  test('an addition by another PC than the scanned one is refused', () async {
    final other = await pc.withAnother();
    garam.instead = (offer) => pc.addBy(other, offer, keys.identity);
    final ask = await joining().read(pc.showing.next.code);

    await expectLater(ask.connect(), throwsA(Refusal.approvalList));

    expect(store.kept, isNull);
    expect(keys.destroyed, [_account]);
  });

  test('a connection that drops while waiting ends nothing', () async {
    garam.drops = 2;
    final ask = await joining().read(pc.showing.next.code);

    await ask.connect();

    expect(store.kept, isNotNull);
  });

  test('an earlier join that fails leaves the later one\'s keys', () async {
    final one = joining();
    final first = await one.read(pc.showing.next.code);
    await one.read(pc.showing.next.code);
    garam.allows = false;
    running = approvalLasts;

    await expectLater(first.connect(), throwsA(isA<JoinRefused>()));

    expect(keys.destroyed, isEmpty);
  });

  test('a sign-out while the list is taken leaves nothing', () async {
    final open = Completer<void>();
    garam.gate = open.future;
    final ask = await joining().read(pc.showing.next.code);

    final connecting = ask.connect();
    while (!garam.asked.any((one) => one.contains('/entries'))) {
      await pumpEventQueue();
    }
    final forgetting = forgetList(store, () async {});
    await pumpEventQueue();
    open.complete();
    await Future.wait([connecting, forgetting]);

    expect(store.kept, isNull);
  });
}
