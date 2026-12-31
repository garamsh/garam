import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_remote/garam_remote.dart';

/// The channel as a system would answer it, which keeps what was asked.
class _System {
  _System({
    this.makes = false,
    this.held = false,
    this.account = 'mine',
    this.fail = const {},
  }) {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMessageHandler(PhoneKeys.channel.name, _handle);
  }

  /// Whether it makes and keeps a receiving key itself, and whether the
  /// one asked about is kept so.
  final bool makes, held;
  final String account;
  final Map<String, String> fail;
  final asked = <String>[];

  /// Answers as a platform does, in bytes that cannot be written.
  Future<ByteData?> _handle(ByteData? message) async {
    const codec = StandardMethodCodec();
    ByteData reply;
    try {
      reply = codec.encodeSuccessEnvelope(
        await answer(codec.decodeMethodCall(message)),
      );
    } on PlatformException catch (error) {
      reply = codec.encodeErrorEnvelope(code: error.code);
    }
    return reply.asUnmodifiableView();
  }

  /// The private key as the system was handed it.
  List<int>? handed;

  Future<Object?> answer(MethodCall call) async {
    asked.add(call.method);
    if (fail[call.method] case final code?) {
      throw PlatformException(code: code);
    }
    final arguments = call.arguments as Map<Object?, Object?>?;
    if (call.method == 'keepReceiving') {
      handed = List.of(arguments!['private']! as Uint8List);
    }
    return switch (call.method) {
      'owner' => account,
      'makeReceiving' => makes,
      'receiving' => {'public': Uint8List(32), 'held': held},
      'agree' => Uint8List(32)..[0] = 1,
      'receivingPrivate' => newAgreementKey().privateKey,
      _ => null,
    };
  }
}

Matcher refused(KeyRefusal why) =>
    throwsA(isA<KeyRefused>().having((error) => error.why, 'why', why));

/// A public key to agree with.
Uint8List _peer() => newAgreementKey().publicKey;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const keys = PhoneKeys('mine');

  test('beginning destroys the old keys, and owns the new last', () async {
    final system = _System(makes: true);
    await keys.begin();
    expect(system.asked, ['destroy', 'begin', 'makeReceiving', 'own']);
  });

  test('two beginnings take turns', () async {
    final system = _System(makes: true);
    await Future.wait([keys.begin(), keys.begin()]);
    const one = ['destroy', 'begin', 'makeReceiving', 'own'];
    expect(system.asked, [...one, ...one]);
  });

  test('a beginning that fails leaves no key', () async {
    final system = _System(fail: {'keepReceiving': 'key'});
    await expectLater(keys.begin(), throwsA(isA<PlatformException>()));
    expect(system.asked.last, 'destroy');
    // The next one is not held up by it.
    await expectLater(keys.begin(), throwsA(isA<PlatformException>()));
  });

  test('keys for a new list are made beside the ones in use', () async {
    final system = _System(makes: true);
    await const PhoneKeys('mine', next: true).begin();
    expect(system.asked, ['discardNext', 'beginNext', 'makeReceiving']);
  });

  test('a new key that fails takes only itself away', () async {
    final system = _System(fail: {'keepReceiving': 'key'});
    await expectLater(
      const PhoneKeys('mine', next: true).begin(),
      throwsA(isA<PlatformException>()),
    );
    expect(system.asked.last, 'discardNext');
    expect(system.asked, isNot(contains('destroy')));
  });

  test('a phone without a screen lock is said to have none', () async {
    _System(fail: {'begin': 'no-lock'});
    await expectLater(keys.begin(), refused(KeyRefusal.noLock));
  });

  test("another account's keys are not read or changed", () async {
    final system = _System(account: 'theirs');
    await expectLater(keys.identity(), refused(KeyRefusal.gone));
    await expectLater(keys.receiving(1), refused(KeyRefusal.gone));
    await expectLater(keys.addReceiving(2), refused(KeyRefusal.gone));
    await expectLater(keys.removeReceiving(1), refused(KeyRefusal.gone));
    expect(system.asked, everyElement('owner'));
  });

  test('a key that is not there is gone', () async {
    _System();
    await expectLater(keys.identity(), refused(KeyRefusal.gone));
  });

  test('a key is used where it is kept', () async {
    final system = _System(held: true);
    await (await keys.receiving(1)).agree(_peer());
    expect(system.asked.last, 'agree');

    final kept = _System(makes: true, fail: {'receivingPrivate': 'locked'});
    await expectLater(
      (await keys.receiving(1)).agree(_peer()),
      refused(KeyRefusal.locked),
    );
    expect(kept.asked.last, 'receivingPrivate');
  });

  test('what the system answers in secret can be wiped', () async {
    _System(held: true);
    final held = await keys.receiving(1);
    (await held.agree(_peer()))!.wipe();

    _System();
    expect(await (await keys.receiving(1)).agree(_peer()), isNotNull);
  });

  test('a locked key is raised, and no peer is taken for bad', () async {
    _System(held: true, fail: {'agree': 'locked'});
    final key = await keys.receiving(1);
    await expectLater(key.agree(_peer()), refused(KeyRefusal.locked));
  });

  test('a peer that is no key never reaches the system', () async {
    final system = _System(held: true);
    final key = await keys.receiving(1);
    expect(await key.agree(Uint8List(32)), isNull);
    expect(await key.agree(Uint8List(31)), isNull);
    expect(system.asked, isNot(contains('agree')));
  });

  test('a private key handed over to be stored is wiped here', () async {
    final system = _System();
    late NewAgreementKey made;
    await PhoneKeys(
      'mine',
      newKey: () => made = newAgreementKey(),
    ).addReceiving(1);
    expect(system.asked, ['owner', 'makeReceiving', 'keepReceiving']);
    expect(system.handed!.toSet().length, greaterThan(1));
    expect(made.privateKey, everyElement(0));
  });

  test('it is wiped where storing it fails', () async {
    _System(fail: {'keepReceiving': 'key'});
    late NewAgreementKey made;
    await expectLater(
      PhoneKeys('mine', newKey: () => made = newAgreementKey()).addReceiving(1),
      throwsA(isA<PlatformException>()),
    );
    expect(made.privateKey, everyElement(0));
  });
}
