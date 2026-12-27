import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_joining.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_remote/garam_remote.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  final messenger =
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  const keys = PhoneJoiningKeys();

  /// The system's key channel, which answers [answers] by the method and
  /// keeps what was asked.
  List<String> system(Object? Function(MethodCall call) answers) {
    final asked = <String>[];
    messenger.setMockMethodCallHandler(PhoneKeys.channel, (call) async {
      final of = (call.arguments as Map<Object?, Object?>?)?['key'];
      asked.add([call.method, ?of].join(' '));
      return answers(call);
    });
    return asked;
  }

  Uint8List point(int first) => Uint8List(65)..[0] = first;

  test('the keys are made anew and their public halves answered', () async {
    final received = newAgreementKey().publicKey;
    final asked = system(
      (call) => switch (call.method) {
        'owner' => 'mine',
        'makeReceiving' => true,
        'publicKey' => point(
          (call.arguments as Map)['key'] == 'identity' ? 1 : 2,
        ),
        'receiving' => {'public': received, 'held': true},
        _ => null,
      },
    );

    final made = await keys.make('mine');

    expect(made.identity.publicKey, point(1));
    expect(made.approval, point(2));
    expect(made.receiving, received);
    expect(asked.take(4), ['destroy', 'begin', 'makeReceiving', 'own']);
    expect(asked, isNot(contains(startsWith('sign'))));
  });

  test('no identity key is kept for an account that has none', () async {
    system((call) => call.method == 'owner' ? null : point(1));

    expect(await keys.identity('mine'), isNull);
  });

  test('a locked phone is not one without keys', () async {
    system((call) => throw PlatformException(code: 'locked'));

    await expectLater(keys.identity('mine'), throwsA(isA<KeyRefused>()));
  });

  test('the running clock is the phone\'s', () async {
    messenger.setMockMethodCallHandler(clockChannel, (call) async => 90000);
    final before = DateTime.now().millisecondsSinceEpoch;

    final moment = await phoneMoment();

    expect(moment.running, const Duration(seconds: 90));
    expect(moment.wall, greaterThanOrEqualTo(before));
  });
}
