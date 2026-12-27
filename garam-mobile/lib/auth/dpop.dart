import 'dart:convert';
import 'dart:typed_data';

import 'device_key.dart';

/// Unpadded base64url, as JOSE and PKCE write bytes.
String base64Url64(List<int> bytes) =>
    base64Url.encode(bytes).replaceAll('=', '');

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
  final header = part({
    'typ': 'dpop+jwt',
    'alg': 'ES256',
    'jwk': {
      'kty': 'EC',
      'crv': 'P-256',
      'x': base64Url64(point.sublist(1, 33)),
      'y': base64Url64(point.sublist(33, 65)),
    },
  });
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
