import 'dart:io';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/devices/remote_build.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('a build that does not ask for it has no remote use', () {
    expect(remoteBuilt, isFalse);
  });

  test(
    'forgetting the phone destroys its keys, the list and what it kept',
    () async {
      FlutterSecureStorage.setMockInitialValues({
        'devices': '{}',
        'peer-key': 'a key',
        'session': 'kept',
      });
      final directory = await Directory.systemTemp.createTemp('peers');
      addTearDown(() => directory.delete(recursive: true));
      final peer = await File('${directory.path}/a-peer').create();
      final asked = <String>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(PhoneKeys.channel, (call) async {
            asked.add(call.method);
            return call.method == 'stateDirectory' ? directory.path : null;
          });

      await forgetPhone();

      expect(asked.first, 'destroy');
      expect(await peer.exists(), isFalse);
      expect(await const FlutterSecureStorage().readAll(), {'session': 'kept'});
    },
  );
}
