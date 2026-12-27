import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

import 'device_key.dart';

/// Unpadded base64url, as JOSE and PKCE write bytes.
String base64Url64(List<int> bytes) =>
    base64Url.encode(bytes).replaceAll('=', '');

/// The public key of [point], uncompressed, as a JWK with the members of
/// RFC 7638's thumbprint in its order.
Map<String, String> _jwk(Uint8List point) => {
  'crv': 'P-256',
  'kty': 'EC',
  'x': base64Url64(point.sublist(1, 33)),
  'y': base64Url64(point.sublist(33, 65)),
};

/// The nonce a provider's ID token carries for garam's app: it names the
/// provider and the key the session is bound to, so a token taken from
/// one phone opens nothing with another's key (ADR-0452 of
/// garam-server).
String appNonce(String provider, Uint8List point) {
  String digest(String text) =>
      base64Url64(sha256.convert(utf8.encode(text)).bytes);
  return digest(
    'garam-app-sign-in\x00$provider\x00${digest(jsonEncode(_jwk(point)))}',
  );
}

/// The DPoP proof (RFC 9449 §4) of [key] for a POST to [target], naming
/// [nonce] where the issuer gave one. [id] is shared by no other proof.
Future<String> dpopProof(
  DeviceKey key, {
  required Uri target,
  required String id,
  required DateTime now,
  String? nonce,
}) async {
  final point = await key.publicPoint();
  String part(Object json) => base64Url64(utf8.encode(jsonEncode(json)));
  final header = part({'typ': 'dpop+jwt', 'alg': 'ES256', 'jwk': _jwk(point)});
  final claims = part({
    'jti': id,
    'htm': 'POST',
    'htu': target.replace(query: null, fragment: null).toString(),
    'iat': now.millisecondsSinceEpoch ~/ 1000,
    'nonce': ?nonce,
  });
  final signed = '$header.$claims';
  final signature = await key.sign(Uint8List.fromList(ascii.encode(signed)));
  return '$signed.${base64Url64(joseSignature(signature))}';
}

/// An ECDSA P-256 signature in DER as the 64 bytes JOSE takes: r then s,
/// each of 32.
Uint8List joseSignature(Uint8List der) {
  // SEQUENCE { INTEGER r, INTEGER s }, each length below 128.
  final joined = Uint8List(64);
  var at = 2;
  for (final end in [32, 64]) {
    if (der.length < at + 2 || der[at] != 0x02) {
      throw const FormatException('not an ECDSA signature');
    }
    var number = der.sublist(at + 2, at + 2 + der[at + 1]);
    at += 2 + der[at + 1];
    // DER puts a zero before a number whose top bit is set.
    while (number.length > 32 && number.first == 0) {
      number = number.sublist(1);
    }
    if (number.length > 32) {
      throw const FormatException('not a P-256 signature');
    }
    joined.setRange(end - number.length, end, number);
  }
  return joined;
}
