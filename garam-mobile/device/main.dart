/// An app that makes and uses the phone's device keys in the places of
/// the system it runs on, says how it went and ends. device/android.sh
/// and device/ios.sh run it; no release holds it.
library;

import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/widgets.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_remote/garam_remote.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const SizedBox());
  String said;
  try {
    await _check();
    said = 'passed';
  } on Object catch (error) {
    said = 'failed: $error';
  }
  await _say('garam-keys-check: $said');
  if (Platform.isIOS) exit(0);
}

Future<void> _say(String line) async {
  // A build for Android prints to the system's log, and the simulator
  // hands on what is written to the output.
  // ignore: avoid_print
  if (Platform.isAndroid) print(line);
  stdout.writeln(line);
  await stdout.flush();
}

Future<void> _check() async {
  const keys = PhoneKeys();
  // The prompt comes only once the activity is in front.
  await Future<void>.delayed(const Duration(seconds: 2));
  await keys.begin();
  final message = Uint8List.fromList(List.generate(64, (i) => i));
  final identity = await keys.identity();
  _expect(identity.publicKey.length == 65, 'the identity key is no point');
  _expect((await identity.sign(message)).first == 0x30, 'no DER signature');

  // Both sides agree on the same bytes, wherever the private half is.
  final first = await keys.receiving(1);
  await _agrees(first);
  await keys.addReceiving(2);
  final second = await keys.receiving(2);
  _expect(
    toBase64(first.publicKey) != toBase64(second.publicKey),
    'two numbers have one key',
  );
  await _agrees(second);
  await keys.removeReceiving(1);
  await _gone(() => keys.receiving(1));

  // The approval key signs for no one who did not answer the system's
  // prompt: android.sh closes it. A simulator has no such prompt.
  final approval = await keys.approval('garam');
  _expect(
    toBase64(approval.publicKey) != toBase64(identity.publicKey),
    'the approval key is the identity key',
  );
  if (Platform.isAndroid) {
    await _say('garam-keys-asking');
    try {
      await approval.sign(message);
      throw StateError('the approval key signed unasked');
    } on KeyRefused catch (refused) {
      _expect(refused.why == KeyRefusal.cancelled, '$refused');
    }
  } else {
    _expect((await approval.sign(message)).first == 0x30, 'no DER signature');
  }

  await keys.destroy();
  await _gone(keys.identity);
  await _gone(() => keys.receiving(2));
}

Future<void> _agrees(AgreementKey key) async {
  final other = newAgreementKey();
  final theirs = ReadAgreementKey(
    other.publicKey,
    () async => Uint8List.fromList(other.privateKey),
  );
  final ours = await key.agree(other.publicKey);
  final same = await theirs.agree(key.publicKey);
  _expect(
    ours != null && same != null && toBase64(ours) == toBase64(same),
    'the receiving key agrees on other bytes',
  );
}

Future<void> _gone(Future<Object> Function() read) async {
  try {
    await read();
  } on KeyRefused catch (refused) {
    _expect(refused.why == KeyRefusal.gone, '$refused');
    return;
  }
  throw StateError('a destroyed key is still there');
}

void _expect(bool held, String otherwise) {
  if (!held) throw StateError(otherwise);
}
