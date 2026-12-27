import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/codec.dart' show version;
import 'package:garam_remote/src/document.dart' show Purpose;
import 'package:test/test.dart';

import 'bytes.dart';
import 'software_key.dart';

const account = 'grn:example/iam/user/1000';

/// When the vectors are of, in milliseconds.
const now = 1800000000000;
const minute = Duration.millisecondsPerMinute;
const day = Duration.millisecondsPerDay;

/// The specification that every implementation is held to.
const specification = '../../specs/remote-devices';

/// A file of vectors, read in its place.
T vectors<T>(String name) =>
    jsonDecode(File('$specification/vectors/$name').readAsStringSync()) as T;

/// The cases of a file, which has some.
List<Json> casesOf(Object? list) {
  final cases = (list! as List<Object?>).cast<Json>();
  expect(cases, isNotEmpty);
  return cases;
}

List<Signed> signedOf(Object? list) => [
  for (final one in list! as List<Object?>) Signed.of(one),
];

/// Holds what [run] does to the reason a case names, null for none.
Future<void> expectRefused(
  Object? reason,
  FutureOr<void> Function() run, [
  String? why,
]) async {
  Refusal? refused;
  try {
    await run();
  } on Refusal catch (refusal) {
    refused = refusal;
  }
  expect(refused?.reason, reason, reason: why);
}

/// Runs a [Refusal]'s own case.
Future<void> expectThrows(Refusal refusal, FutureOr<void> Function() run) =>
    expectRefused(refusal.reason, run);

/// A device with its private keys.
final class Actor {
  Actor._(this.identity, this.approval, this.receiving, this.device);

  static Future<Actor> of(
    Kind kind,
    Role role,
    String name,
    List<int> suites,
  ) async {
    final identity = SoftwareKey();
    final approval = SoftwareKey();
    final pair = newAgreementKey();
    Device device(Signed keys) => Device(
      approvalKey: kind == Kind.browser
          ? null
          : ApprovalKey.p256(approval.publicKey),
      identityKey: identity.publicKey,
      keyDocument: keys,
      kind: kind,
      name: name,
      role: role,
      suites: suites,
    );
    final unsigned = device(Signed(fromHex(''), fromHex('')));
    final keys = await KeyDocument(
      account: account,
      at: now,
      device: unsigned.id,
      keys: [ReceivingKey(key: pair.publicKey, number: 1, suites: suites)],
      sequence: 1,
    ).sign(identity);
    return Actor._(
      identity,
      approval,
      keyOf(pair.publicKey, pair.privateKey),
      device(keys),
    );
  }

  final SoftwareKey identity, approval;
  final AgreementKey receiving;
  final Device device;

  Hash get id => device.id;
}

typedef Cast = ({Actor pc, Actor laptop, Actor phone, Actor browser});

Future<Cast> newCast() async => (
  pc: await Actor.of(Kind.pc, Role.both, 'Studio PC', [1, 2]),
  laptop: await Actor.of(Kind.pc, Role.host, '노트북', [1, 2]),
  phone: await Actor.of(Kind.phone, Role.viewer, 'Phone 📱', [1]),
  browser: await Actor.of(Kind.browser, Role.viewer, 'Browser', [2]),
);

/// A list of devices, the first of which signed for all.
Future<DeviceList> listed(Actor first, [List<Actor> others = const []]) async {
  final list = await DeviceList.begin(
    account,
    now,
    first.device,
    first.approval,
  );
  for (final one in others) {
    list.take(await signAdd(list, one, first));
  }
  return list;
}

/// Signs for a device that no approval checked.
Future<Signed> signAdd(DeviceList list, Actor adds, Actor by) =>
    Signed.sign(Purpose.listEntry, {
      'account': account,
      'at': now,
      'device': adds.device.json,
      'op': 'add',
      'previous': list.newest.text,
      'sequence': list.sequence + 1,
      'signer': by.id.text,
      'v': version,
    }, by.approval);

Future<Signed> signLeaving(Actor browser, Hash entry) =>
    Signed.sign(Purpose.leaving, {
      'account': account,
      'device': browser.id.text,
      'entry': entry.text,
      'v': version,
    }, browser.identity);
