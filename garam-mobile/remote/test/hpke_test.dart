import 'dart:convert';
import 'dart:typed_data';

import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/boringssl.dart';
import 'package:garam_remote/src/hpke.dart';
import 'package:test/test.dart';

import 'bytes.dart';
import 'rfc9180.dart';

/// A key of a system that answers what it is told to.
final class _Answers implements AgreementKey {
  _Answers(this.publicKey, this.answer);

  @override
  final Uint8List publicKey;
  final Uint8List? answer;

  @override
  Future<Uint8List?> agree(Uint8List peer) async => answer;
}

void main() {
  for (final one in rfc9180) {
    final aead = Aead.values.singleWhere((aead) => aead.id == one.aead);
    final recipient = fromHex(one.recipient);
    final enc = fromHex(one.enc);
    final info = fromHex(one.info);
    final aad = fromHex(one.aad);
    final plaintext = fromHex(one.plaintext);
    final ciphertext = fromHex(one.ciphertext);
    final key = keyOf(recipient, fromHex(one.recipientPrivate));

    group('RFC 9180, ${aead.name}', () {
      test('derives the shared secret, the key and the nonce', () {
        final agreed = x25519(fromHex(one.recipientPrivate), enc)!;
        expect(agreed, x25519(fromHex(one.oncePrivate), recipient));
        final keys = HpkeKeys.of(
          aead,
          agreed: agreed,
          enc: enc,
          recipient: recipient,
          info: info,
        );
        expect(toHex(keys.shared), one.shared);
        expect(toHex(keys.key), one.key);
        expect(toHex(keys.nonce), one.nonce);
      });

      test('seals and opens the same bytes', () async {
        final sealed = sealHpkeWith(
          fromHex(one.oncePrivate),
          aead,
          recipient: recipient,
          info: info,
          aad: aad,
          plaintext: plaintext,
        )!;
        expect(toHex(sealed.enc), one.enc);
        expect(toHex(sealed.ciphertext), one.ciphertext);
        expect(
          await openHpke(
            aead,
            recipient: key,
            enc: enc,
            info: info,
            aad: aad,
            ciphertext: ciphertext,
          ),
          plaintext,
        );
      });

      Future<Uint8List?> open({
        AgreementKey? by,
        Aead? using,
        Uint8List? from,
        Uint8List? about,
        Uint8List? beside,
        Uint8List? sealed,
      }) => openHpke(
        using ?? aead,
        recipient: by ?? key,
        enc: from ?? enc,
        info: about ?? info,
        aad: beside ?? aad,
        ciphertext: sealed ?? ciphertext,
      );

      test('opens nothing that was changed', () async {
        expect(await open(), plaintext, reason: 'control');
        expect(await open(about: turned(info, 0)), isNull);
        expect(await open(about: Uint8List(0)), isNull);
        expect(await open(beside: turned(aad, 0)), isNull);
        expect(await open(beside: Uint8List(0)), isNull);
        expect(await open(sealed: turned(ciphertext, 0)), isNull);
        final last = ciphertext.length - 1;
        expect(await open(sealed: turned(ciphertext, last)), isNull);
        expect(await open(sealed: ciphertext.sublist(0, last)), isNull);
        expect(await open(sealed: Uint8List(aeadTagBytes - 1)), isNull);
        expect(await open(sealed: Uint8List(0)), isNull);
        expect(await open(from: turned(enc, 0)), isNull);
        final other = Aead.values.singleWhere((other) => other != aead);
        expect(await open(using: other), isNull);
        final stranger = newAgreementKey();
        expect(
          await open(by: keyOf(stranger.publicKey, stranger.privateKey)),
          isNull,
        );
        // The recipient's public key is part of what is derived.
        expect(
          await open(
            by: keyOf(stranger.publicKey, fromHex(one.recipientPrivate)),
          ),
          isNull,
        );
      });

      test('refuses a key that is none', () async {
        final sent = Uint8List.fromList([...enc, 0]);
        final wrong = {
          'short': enc.sublist(0, 31),
          'long': sent,
          'empty': Uint8List(0),
          // Points of a small order, with which every key agrees on zeros.
          'zero': Uint8List(32),
          'one': Uint8List(32)..[0] = 1,
        };
        for (final MapEntry(key: name, value: public) in wrong.entries) {
          expect(await open(from: public), isNull, reason: name);
          expect(
            sealHpke(
              aead,
              recipient: public,
              info: info,
              aad: aad,
              plaintext: plaintext,
            ),
            isNull,
            reason: name,
          );
        }
      });

      test('refuses what a system agreed on wrongly', () async {
        Uint8List agreed() => x25519(fromHex(one.recipientPrivate), enc)!;
        expect(
          await open(by: _Answers(recipient, agreed())),
          plaintext,
          reason: 'control',
        );
        expect(await open(by: _Answers(recipient, null)), isNull);
        expect(
          await open(by: _Answers(recipient, agreed().sublist(1))),
          isNull,
        );
        // Sealed by one who chose the public key so that all agree on
        // zeros: without the check it opens.
        final zeros = HpkeKeys.of(
          aead,
          agreed: Uint8List(32),
          enc: Uint8List(32),
          recipient: recipient,
          info: info,
        );
        final forged = aeadSeal(aead, zeros.key, zeros.nonce, aad, plaintext);
        expect(
          await open(
            by: _Answers(recipient, Uint8List(32)),
            from: Uint8List(32),
            sealed: forged,
          ),
          isNull,
        );
      });
    });
  }

  test('each message has a key of its own', () async {
    final pair = newAgreementKey();
    final key = keyOf(pair.publicKey, pair.privateKey);
    final info = utf8.encode('info');
    final empty = Uint8List(0);
    Sealed seal(Uint8List plaintext) => sealHpke(
      Aead.chaCha20Poly1305,
      recipient: pair.publicKey,
      info: info,
      aad: empty,
      plaintext: plaintext,
    )!;
    final first = seal(empty), second = seal(empty);
    expect(first.enc, isNot(second.enc));
    expect(first.ciphertext, isNot(second.ciphertext));
    for (final one in [first, second]) {
      expect(
        await openHpke(
          Aead.chaCha20Poly1305,
          recipient: key,
          enc: one.enc,
          info: info,
          aad: empty,
          ciphertext: one.ciphertext,
        ),
        isEmpty,
      );
    }
  });
}
