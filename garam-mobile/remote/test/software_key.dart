import 'dart:ffi';
import 'dart:typed_data';

import 'package:boring/boring.dart';
import 'package:garam_remote/garam_remote.dart';
import 'package:garam_remote/src/boringssl.dart' show p256PointBytes, sha256;

void _must(int done, String call) {
  if (done != 1) throw StateError('$call: ${extractBoringSslError()}');
}

/// A P-256 key in memory, which signs as a system's own does. It lives as
/// long as the tests do.
final class SoftwareKey implements SigningKey {
  SoftwareKey() : _key = EC_KEY_new_by_curve_name(NID_X9_62_prime256v1) {
    _must(EC_KEY_generate_key(_key), 'EC_KEY_generate_key');
  }

  final Pointer<EC_KEY> _key;

  @override
  late final Uint8List publicKey = BoringArena.using((arena) {
    final out = arena<Uint8>(p256PointBytes);
    final length = EC_POINT_point2oct(
      EC_KEY_get0_group(_key),
      EC_KEY_get0_public_key(_key),
      point_conversion_form_t.POINT_CONVERSION_UNCOMPRESSED,
      out,
      p256PointBytes,
      nullptr,
    );
    _must(length == p256PointBytes ? 1 : 0, 'EC_POINT_point2oct');
    return Uint8List.fromList(out.asTypedList(length));
  });

  @override
  Future<Uint8List> sign(Uint8List message) async => BoringArena.using((arena) {
    final digest = sha256(message);
    final out = arena<Uint8>(ECDSA_size(_key));
    final length = arena<UnsignedInt>();
    final done = ECDSA_sign(
      0,
      arena.copyBytes(digest),
      digest.length,
      out,
      length,
      _key,
    );
    _must(done, 'ECDSA_sign');
    return Uint8List.fromList(out.asTypedList(length.value));
  });
}

/// A key that its store does not give.
final class LockedKey implements SigningKey {
  LockedKey(this.publicKey);

  @override
  final Uint8List publicKey;

  @override
  Future<Uint8List> sign(Uint8List message) async =>
      throw StateError('the key is locked');
}
