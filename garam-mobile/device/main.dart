/// An app that makes and uses the phone's device keys in the places of
/// the system it runs on, says how it went and ends. device/android.sh
/// and device/ios.sh run it; no release holds it.
library;

import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:garam_mobile/devices/phone_joining.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/notices/phone_push.dart';
import 'package:garam_remote/garam_remote.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const SizedBox());
  String said;
  try {
    await _wakesOnlyWhenAllowed();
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
  const keys = PhoneKeys('check');
  // The prompt comes only once the activity is in front.
  await Future<void>.delayed(const Duration(seconds: 2));
  await keys.begin();
  final message = Uint8List.fromList(List.generate(64, (i) => i));
  final identity = await keys.identity();
  _expect(identity.publicKey.length == 65, 'the identity key is no point');
  _expect(await provesItself(identity, message), 'the identity key');
  await _gone(const PhoneKeys('another').identity);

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
  // The base point of zeros is no key to agree with.
  _expect(await second.agree(Uint8List(32)) == null, 'agreed with zeros');
  try {
    await keys.addReceiving(2);
    throw StateError('a number was used twice');
  } on PlatformException catch (error) {
    _expect(error.code == 'taken', error.code);
  }
  await keys.removeReceiving(1);
  await _gone(() => keys.receiving(1));

  // The approval key signs for no one who did not answer the system's
  // prompt: android.sh closes the first and answers the second. A
  // simulator has no such prompt.
  final approval = await keys.approval('garam');
  _expect(
    toBase64(approval.publicKey) != toBase64(identity.publicKey),
    'the approval key is the identity key',
  );
  if (Platform.isAndroid) {
    final asks = await PhoneKeys.channel.invokeMapMethod<String, Object?>(
      'approvalAsks',
    );
    // A time of grace is a number of seconds above zero.
    _expect(asks!['required'] == true, 'the approval key asks for nobody');
    _expect((asks['seconds']! as int) <= 0, 'a time of grace: $asks');
    await _say('garam-keys-asking-close');
    try {
      await approval.sign(message);
      throw StateError('the approval key signed unasked');
    } on KeyRefused catch (refused) {
      _expect(refused.why == KeyRefusal.cancelled, '$refused');
    }
    await _say('garam-keys-asking-pin');
  }
  _expect(await provesItself(approval, message), 'the approval key');

  await keys.destroy();
  await _gone(keys.identity);
  await _gone(() => keys.receiving(2));

  // What joining a list is handed (lib/devices/phone_joining.dart).
  const joining = PhoneJoiningKeys();
  final made = await joining.make('check');
  _expect(
    toBase64((await joining.identity('check'))!) ==
        toBase64(made.identity.publicKey),
    'another identity key is kept than the one made',
  );
  await joining.destroy('check');
  _expect(await joining.identity('check') == null, 'the keys are still there');

  await _twoSlots();

  final before = await phoneMoment();
  await Future<void>.delayed(const Duration(seconds: 1));
  final passed = (await phoneMoment()).running - before.running;
  _expect(
    passed >= const Duration(milliseconds: 900) &&
        passed < const Duration(seconds: 10),
    'the running clock gave $passed for a second',
  );
}

/// The keys of a new list are made beside those in use, and take their
/// place only by their own identity key.
Future<void> _twoSlots() async {
  const inUse = PhoneKeys('check');
  const next = PhoneKeys('check', next: true);
  const joining = PhoneJoiningKeys();
  final old = (await joining.make('check')).identity.publicKey;

  await next.discard();
  final made = (await joining.makeNext('check')).identity.publicKey;
  _expect(toBase64(made) != toBase64(old), 'the new keys are the old');
  final message = Uint8List.fromList(List.generate(64, (i) => i));
  _expect(await provesItself(await next.identity(), message), 'a new key');
  _expect(await joining.holds('check', made), 'the new keys are not held');
  _expect(await joining.holds('check', old), 'the old keys are not held');

  // Dropped, they leave those in use as they were.
  await joining.discardNext();
  await _gone(next.identity);
  _expect(!await joining.holds('check', made), 'dropped keys are held');
  _expect(await joining.approves('check'), 'the approval key went');

  final taken = (await joining.makeNext('check')).identity.publicKey;
  try {
    await inUse.adopt(made);
    throw StateError('keys were taken up by another identity key');
  } on KeyRefused catch (refused) {
    _expect(refused.why == KeyRefusal.gone, '$refused');
  }
  for (var time = 0; time < 2; time++) {
    await joining.adoptNext('check', taken);
    _expect(
      toBase64((await joining.identity('check'))!) == toBase64(taken),
      'the new keys did not take the place of the old',
    );
  }
  await _agrees(await inUse.receiving(1));
  await _gone(next.identity);
  await inUse.destroy();
}

/// Firebase is begun, and an iPhone registers with APNs, by nothing but a
/// token asked for where notifications are allowed. Android 11 allows
/// them, and 13 and an iPhone not until their prompt. The Firebase project
/// is device/firebase.json's, which is none, so no token comes.
Future<void> _wakesOnlyWhenAllowed() async {
  const push = NativePush();
  Future<bool> begun() async =>
      (await NativePush.channel.invokeMethod<bool>('begun'))!;
  Future<void> tried(Future<Object?> call) async {
    try {
      await call.timeout(const Duration(seconds: 10));
    } on Exception catch (error) {
      await _say('garam-push: ${error.runtimeType}');
    }
  }

  _expect(!await begun(), 'begun by the start of the app');
  final asks = await push.prompts();
  final may = await push.may();
  _expect(may == (asks ? 'off' : 'allowed'), 'notifications are $may');
  await tried(push.stop());
  _expect(!await begun(), 'begun to delete nothing');
  if (asks) {
    _expect(await push.start() == null, 'a token nobody allowed');
    _expect(!await begun(), 'begun unallowed');
  } else {
    // So that the answers above are known to be able to say otherwise.
    await tried(push.start());
    _expect(await begun(), 'a token was asked of nothing');
    await tried(push.stop());
  }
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
  // What opens an envelope wipes what was agreed.
  ours!.wipe();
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
