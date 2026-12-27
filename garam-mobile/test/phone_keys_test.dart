import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_remote/garam_remote.dart';

/// The channel as a system would answer it, which keeps what was asked.
class _System {
  _System({this.holdsX25519 = false, this.fail = const {}}) {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(PhoneKeys.channel, answer);
  }

  final bool holdsX25519;
  final Map<String, String> fail;
  final asked = <String>[];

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
      'holdsX25519' => holdsX25519,
      'receivingPublic' => Uint8List(32),
      _ => null,
    };
  }
}

Matcher refused(KeyRefusal why) =>
    throwsA(isA<KeyRefused>().having((error) => error.why, 'why', why));

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const keys = PhoneKeys();

  test('beginning destroys the old keys before it makes new ones', () async {
    final system = _System(holdsX25519: true);
    await keys.begin();
    expect(system.asked, ['destroy', 'begin', 'holdsX25519', 'makeReceiving']);
  });

  test('a beginning that fails leaves no key', () async {
    final system = _System(fail: {'keepReceiving': 'key'});
    await expectLater(keys.begin(), throwsA(isA<PlatformException>()));
    expect(system.asked.last, 'destroy');
  });

  test('a phone without a screen lock is said to have none', () async {
    _System(fail: {'begin': 'no-lock'});
    await expectLater(keys.begin(), refused(KeyRefusal.noLock));
  });

  test('a key that is not there is gone', () async {
    _System();
    await expectLater(keys.identity(), refused(KeyRefusal.gone));
  });

  test('a private key handed over to be stored is wiped here', () async {
    final system = _System();
    late NewAgreementKey made;
    await PhoneKeys(newKey: () => made = newAgreementKey()).addReceiving(1);
    expect(system.asked, ['holdsX25519', 'keepReceiving']);
    expect(system.handed!.toSet().length, greaterThan(1));
    expect(made.privateKey, everyElement(0));
  });

  test('it is wiped where storing it fails', () async {
    _System(fail: {'keepReceiving': 'key'});
    late NewAgreementKey made;
    await expectLater(
      PhoneKeys(newKey: () => made = newAgreementKey()).addReceiving(1),
      throwsA(isA<PlatformException>()),
    );
    expect(made.privateKey, everyElement(0));
  });
}
