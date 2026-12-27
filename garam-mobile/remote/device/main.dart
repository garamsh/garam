/// An app that opens and seals the vectors of RFC 9180 on the phone it
/// runs on, says how it went and ends. It shows that BoringSSL is in the
/// app that the build made and answers there. device/android.sh and
/// device/ios.sh run it; no release holds it.
library;

import 'dart:io';

import 'package:garam_remote/src/boringssl.dart';
import 'package:garam_remote/src/hpke.dart';
import 'package:garam_remote/src/keys.dart';

import '../test/bytes.dart';
import '../test/rfc9180.dart';

Future<void> main() async {
  String said;
  try {
    var opened = 0;
    for (final one in rfc9180) {
      await _check(one);
      opened++;
    }
    said = 'passed $opened of ${rfc9180.length}';
  } on Object catch (error) {
    said = 'failed: $error';
  }
  final line = 'garam-remote-check: $said';
  // A release for Android prints to the system's log, and the simulator
  // hands on what is written to the output.
  // ignore: avoid_print
  if (Platform.isAndroid) print(line);
  stdout.writeln(line);
  await stdout.flush();
  if (Platform.isIOS) exit(0);
}

Future<void> _check(Rfc9180 one) async {
  final aead = Aead.values.singleWhere((aead) => aead.id == one.aead);
  final recipient = fromHex(one.recipient);
  final info = fromHex(one.info), aad = fromHex(one.aad);
  final sealed = sealHpkeWith(
    fromHex(one.oncePrivate),
    aead,
    recipient: recipient,
    info: info,
    aad: aad,
    plaintext: fromHex(one.plaintext),
  );
  _same(toHex(sealed!.ciphertext), one.ciphertext);

  // One with a key of its own reaches the system's random numbers.
  final pair = newAgreementKey();
  for (final (key, message) in [
    (keyOf(recipient, fromHex(one.recipientPrivate)), sealed),
    (
      keyOf(pair.publicKey, pair.privateKey),
      sealHpke(
        aead,
        recipient: pair.publicKey,
        info: info,
        aad: aad,
        plaintext: fromHex(one.plaintext),
      )!,
    ),
  ]) {
    Future<String> open(Sealed message) async => toHex(
      await openHpke(
            aead,
            recipient: key,
            enc: message.enc,
            info: info,
            aad: aad,
            ciphertext: message.ciphertext,
          ) ??
          const [],
    );
    _same(await open(message), one.plaintext);
    final changed = turned(message.ciphertext, 0);
    _same(await open((enc: message.enc, ciphertext: changed)), '');
  }
}

void _same(String got, String want) {
  if (got != want) throw StateError('got "$got", want "$want"');
}
