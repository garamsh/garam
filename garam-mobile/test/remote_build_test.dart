import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/devices/remote_build.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('a build that does not ask for it has no remote use', () {
    expect(remoteBuilt, isFalse);
  });

  test('forgetting the phone destroys its keys and the list', () async {
    FlutterSecureStorage.setMockInitialValues({'devices': '{}'});
    final asked = <String>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(PhoneKeys.channel, (call) async {
          asked.add(call.method);
          return null;
        });

    await forgetPhone();

    expect(asked, ['destroy']);
    expect(await const FlutterSecureStorage().read(key: 'devices'), isNull);
  });
}
