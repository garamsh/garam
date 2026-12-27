import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/adding.dart';
import 'package:garam_mobile/devices/devices_port.dart' show AddScan;
import 'package:garam_mobile/devices/kept_list.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/devices/relay.dart';
import 'package:garam_remote/garam_remote.dart';

import '../remote/test/software_key.dart';

const _account = 'grn:example/iam/user/1000';
const _wall = 1800000000000;

Device _device(
  SoftwareKey identity,
  SoftwareKey approval,
  Signed keys,
  Kind kind,
  String name,
) => Device(
  approvalKey: ApprovalKey.p256(approval.publicKey),
  identityKey: identity.publicKey,
  keyDocument: keys,
  kind: kind,
  name: name,
  role: kind == Kind.phone ? Role.viewer : Role.both,
  suites: kind == Kind.pc ? const [1, 2] : const [1],
);

Future<Device> _made(
  SoftwareKey identity,
  SoftwareKey approval,
  Kind kind,
  String name,
) async {
  final unsigned = _device(
    identity,
    approval,
    Signed(Uint8List(0), Uint8List(0)),
    kind,
    name,
  );
  return _device(
    identity,
    approval,
    await KeyDocument(
      account: _account,
      at: _wall,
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
  );
}

/// The approval key as the phone has it, which the person may turn back
/// from.
class _Approval implements SigningKey {
  _Approval(this.key);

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

class _Keys implements AllowingKeys {
  final own = SoftwareKey();
  late final held = _Approval(SoftwareKey());
  String? reason;

  @override
  Future<SigningKey> identity(String account) async => own;

  @override
  Future<SigningKey> approval(String account, String shown) async {
    reason = shown;
    return held;
  }
}

/// The phone, a list it is in, a new PC and garam between them.
class _World {
  final keys = _Keys();
  final pc = SoftwareKey();
  final pcApproval = SoftwareKey();
  late DeviceList list;
  late Device self;
  Standing standing = Standing.latest;

  /// How long the phone has been on.
  var running = Duration.zero;

  String? open;
  final parts = <String, Object?>{};
  final asked = <String>[];
  Signed? appended;
  var followed = 0;

  /// The answers the requests starting so get first.
  final fails = <String, int>{};

  /// Set, the new PC gives its offer only after this many looks.
  var late = 0;
  NewShowing? showing;
  Signed? shown;

  Future<void> start() async {
    self = await _made(keys.own, keys.held.key, Kind.phone, '휴대폰');
    list = await DeviceList.begin(_account, _wall, self, keys.held.key);
  }

  Moment moment() => Moment(wall: _wall, running: running);

  /// The PC finds the approval and shows its code.
  Future<String> show() async {
    final device = await _made(pc, pcApproval, Kind.pc, '새 PC');
    final answer = await AsNew(
      account: _account,
      device: device,
      identity: pc,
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
      open = (body! as Map<String, Object?>)['approval']! as String;
      return (201, <String, Object?>{});
    }
    if (method == 'GET' && path == '/v1/me/remote/approvals') {
      return (
        200,
        <String, Object?>{
          'approval': open,
          if (late-- <= 0) 'newOffer': shown!.json,
        },
      );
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
      appended = Signed.of(body);
      return (201, <String, Object?>{});
    }
    return (404, <String, Object?>{});
  }

  Adding adding() => Adding(
    relay: Relay(call),
    follow: () async {
      followed++;
      return (list: list, own: self.id, standing: standing);
    },
    keys: keys,
    now: () async => moment(),
    reason: '새 PC를 허용합니다',
    timer: (_, over) => Timer(Duration.zero, over),
  );

  Future<AddScan> begin() =>
      adding().begin(scanner: (_) => const SizedBox.shrink());
}

void main() {
  late _World world;
  setUp(() async => await (world = _World()).start());

  test('the new PC that scanned is added by an entry it takes', () async {
    world.late = 2;
    final scan = await world.begin();
    final ask = await scan.read(await world.show());

    expect(ask.pcName, '새 PC');
    expect(world.appended, isNull);
    // What the phone gave is what the new PC takes.
    final sponsor = world.showing!.offer(
      Signed.of((world.parts['listed-offer']! as Map)['document']),
      Hash.read((world.parts['proof']! as Map)['value']),
      world.moment(),
    );
    expect(sponsor.device.id, world.self.id);

    expect(await ask.allow(), isTrue);
    expect(world.keys.reason, '새 PC를 허용합니다');
    world.list.take(world.appended!);
    expect(world.list.devices.map((one) => one.name), contains('새 PC'));
  });

  test('a list that is not garam\'s latest begins no approval', () async {
    world.standing = Standing.forked;

    await expectLater(world.begin(), throwsA(isA<AddRefused>()));
    expect(world.open, isNull);
  });

  test('a list that parted since adds nothing', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.standing = Standing.behind;

    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('turning back from the phone\'s check gives garam no entry', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());
    world.keys.held.refuses = true;

    expect(await ask.allow(), isFalse);
    expect(world.appended, isNull);

    world.keys.held.refuses = false;
    expect(await ask.allow(), isTrue);
  });

  for (final (name, spend) in <(String, void Function(_World))>[
    ('before the person says yes', (world) => world.running = approvalLasts),
    (
      'while the prompt is up',
      (world) => world.keys.held.asking = () => world.running = approvalLasts,
    ),
  ]) {
    test('a time that ends $name gives garam no entry', () async {
      final scan = await world.begin();
      final ask = await scan.read(await world.show());
      spend(world);

      await expectLater(ask.allow(), throwsA(anything));
      expect(world.appended, isNull);
    });
  }

  test('an approval that was ended takes no offer', () async {
    final scan = await world.begin();
    final code = await world.show();
    world.open = 'another';

    await expectLater(scan.read(code), throwsA(isA<AddRefused>()));
    expect(world.parts, isEmpty);
  });

  test('a cancelled approval is ended and adds nothing', () async {
    final scan = await world.begin();
    final ask = await scan.read(await world.show());

    await scan.cancel();

    expect(world.open, isNull);
    await expectLater(ask.allow(), throwsA(isA<AddRefused>()));
    expect(world.appended, isNull);
  });

  test('an error that passes is asked through', () async {
    final scan = await world.begin();
    final code = await world.show();
    world.fails['GET /v1/me/remote/approvals'] = 1;
    world.fails['PUT'] = 1;
    final ask = await scan.read(code);
    world.fails['POST /v1/me/remote/lists'] = 1;

    expect(await ask.allow(), isTrue);
    expect(world.appended, isNotNull);
  });
}
