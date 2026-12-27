/// The one file that calls package:boring, which is Google's BoringSSL
/// (ADR-0461). Every other file of the app reaches it through here, and
/// test/boundary_test.dart holds that.
///
/// Nothing here waits, so that no other code runs between a call and the
/// reading of its thread's errors. What is copied for a call is scrubbed
/// as it is freed.
library;

import 'dart:ffi';
import 'dart:typed_data';

import 'package:boring/boring.dart';

const sha256Bytes = 32;

/// The length of an X25519 key, public or private, and of what two agree
/// on.
const x25519Bytes = 32;

/// The length of an uncompressed P-256 point, which begins with 0x04.
const p256PointBytes = 65;

/// The length of the two numbers of a P-256 signature, one after the
/// other.
const p256SignatureBytes = 64;

/// Both AEADs have a tag of 16 bytes and a nonce of 12.
const aeadTagBytes = 16;
const aeadNonceBytes = 12;

/// The AEADs of the two suites, by their IDs in RFC 9180.
enum Aead {
  aes256Gcm(2),
  chaCha20Poly1305(3);

  const Aead(this.id);

  final int id;

  Pointer<EVP_AEAD> get _algorithm => switch (this) {
    aes256Gcm => EVP_aead_aes_256_gcm(),
    chaCha20Poly1305 => EVP_aead_chacha20_poly1305(),
  };
}

/// A call that fails for want of memory alone.
void _must(bool done, String call) {
  if (!done) throw StateError('$call: ${extractBoringSslError()}');
}

Uint8List _copy(Pointer<Uint8> from, int length) =>
    Uint8List.fromList(from.asTypedList(length));

Uint8List sha256(Uint8List data) => BoringArena.using((arena) {
  final out = arena<Uint8>(sha256Bytes);
  _must(
    EVP_Digest(
          arena.copyBytes<Void>(data),
          data.length,
          out,
          nullptr,
          EVP_sha256(),
          nullptr,
        ) ==
        1,
    'EVP_Digest',
  );
  return _copy(out, sha256Bytes);
});

/// HKDF-Extract with SHA-256.
Uint8List hkdfExtract(Uint8List salt, Uint8List secret) =>
    BoringArena.using((arena) {
      final out = arena<Uint8>(sha256Bytes);
      _must(
        HKDF_extract(
              out,
              arena<Size>(),
              EVP_sha256(),
              arena.copyBytes(secret),
              secret.length,
              arena.copyBytes(salt),
              salt.length,
            ) ==
            1,
        'HKDF_extract',
      );
      return _copy(out, sha256Bytes);
    });

/// HKDF-Expand with SHA-256.
Uint8List hkdfExpand(Uint8List key, Uint8List info, int length) =>
    BoringArena.using((arena) {
      final out = arena<Uint8>(length);
      _must(
        HKDF_expand(
              out,
              length,
              EVP_sha256(),
              arena.copyBytes(key),
              key.length,
              arena.copyBytes(info),
              info.length,
            ) ==
            1,
        'HKDF_expand',
      );
      return _copy(out, length);
    });

({Uint8List publicKey, Uint8List privateKey}) newX25519() =>
    BoringArena.using((arena) {
      final public = arena<Uint8>(x25519Bytes);
      final private = arena<Uint8>(x25519Bytes);
      X25519_keypair(public, private);
      return (
        publicKey: _copy(public, x25519Bytes),
        privateKey: _copy(private, x25519Bytes),
      );
    });

/// The public half of an X25519 key.
Uint8List x25519Public(Uint8List privateKey) {
  if (privateKey.length != x25519Bytes) {
    throw ArgumentError.value(privateKey.length, 'privateKey', 'not 32 bytes');
  }
  return BoringArena.using((arena) {
    final out = arena<Uint8>(x25519Bytes);
    X25519_public_from_private(out, arena.copyBytes(privateKey));
    return _copy(out, x25519Bytes);
  });
}

/// What an X25519 key and another's public one agree on, or null where
/// the other is none: of another length, or one that gives only zeros.
Uint8List? x25519(Uint8List privateKey, Uint8List peer) {
  if (privateKey.length != x25519Bytes) {
    throw ArgumentError.value(privateKey.length, 'privateKey', 'not 32 bytes');
  }
  if (peer.length != x25519Bytes) return null;
  return BoringArena.using((arena) {
    final out = arena<Uint8>(x25519Bytes);
    if (X25519(out, arena.copyBytes(privateKey), arena.copyBytes(peer)) != 1) {
      ERR_clear_error();
      return null;
    }
    return _copy(out, x25519Bytes);
  });
}

/// The ciphertext with its tag after it.
Uint8List aeadSeal(
  Aead aead,
  Uint8List key,
  Uint8List nonce,
  Uint8List aad,
  Uint8List plaintext,
) => BoringArena.using((arena) {
  final room = plaintext.length + aeadTagBytes;
  final out = arena<Uint8>(room);
  final length = arena<Size>();
  _must(
    EVP_AEAD_CTX_seal(
          _keyed(arena, aead, key),
          out,
          length,
          room,
          arena.copyBytes(nonce),
          nonce.length,
          arena.copyBytes(plaintext),
          plaintext.length,
          arena.copyBytes(aad),
          aad.length,
        ) ==
        1,
    'EVP_AEAD_CTX_seal',
  );
  return _copy(out, length.value);
});

/// The plaintext, or null where the tag does not hold.
Uint8List? aeadOpen(
  Aead aead,
  Uint8List key,
  Uint8List nonce,
  Uint8List aad,
  Uint8List sealed,
) => BoringArena.using((arena) {
  final out = arena<Uint8>(sealed.length);
  final length = arena<Size>();
  final opened = EVP_AEAD_CTX_open(
    _keyed(arena, aead, key),
    out,
    length,
    sealed.length,
    arena.copyBytes(nonce),
    nonce.length,
    arena.copyBytes(sealed),
    sealed.length,
    arena.copyBytes(aad),
    aad.length,
  );
  if (opened != 1) {
    ERR_clear_error();
    return null;
  }
  return _copy(out, length.value);
});

Pointer<EVP_AEAD_CTX> _keyed(BoringArena arena, Aead aead, Uint8List key) {
  final context = EVP_AEAD_CTX_new(
    aead._algorithm,
    arena.copyBytes(key),
    key.length,
    aeadTagBytes,
  );
  _must(context != nullptr, 'EVP_AEAD_CTX_new');
  return arena.register(context, EVP_AEAD_CTX_free);
}

/// HMAC with SHA-256.
Uint8List hmacSha256(Uint8List key, Uint8List data) =>
    BoringArena.using((arena) {
      final out = arena<Uint8>(sha256Bytes);
      final done = HMAC(
        EVP_sha256(),
        arena.copyBytes<Void>(key),
        key.length,
        arena.copyBytes(data),
        data.length,
        out,
        arena<UnsignedInt>(),
      );
      _must(done != nullptr, 'HMAC');
      return _copy(out, sha256Bytes);
    });

/// Whether two texts of bytes are the same, in a time that tells only
/// whether their lengths are.
bool sameSecret(Uint8List a, Uint8List b) =>
    a.length == b.length &&
    BoringArena.using(
      (arena) =>
          CRYPTO_memcmp(
            arena.copyBytes<Void>(a),
            arena.copyBytes<Void>(b),
            a.length,
          ) ==
          0,
    );

Uint8List randomBytes(int length) => BoringArena.using((arena) {
  final out = arena<Uint8>(length);
  _must(RAND_bytes(out, length) == 1, 'RAND_bytes');
  return _copy(out, length);
});

/// Whether [signature], two numbers of 32 bytes, is that of the P-256 key
/// at [point] over the SHA-256 of [message].
bool verifyP256(Uint8List point, Uint8List message, Uint8List signature) {
  if (signature.length != p256SignatureBytes) return false;
  final digest = sha256(message);
  return BoringArena.using((arena) {
    final key = _p256(arena, point);
    if (key == null) return false;
    final valid =
        ECDSA_verify_p1363(
          arena.copyBytes(digest),
          digest.length,
          arena.copyBytes(signature),
          signature.length,
          key,
        ) ==
        1;
    ERR_clear_error();
    return valid;
  });
}

/// Whether [point] is an uncompressed point of P-256.
bool isP256Point(Uint8List point) =>
    BoringArena.using((arena) => _p256(arena, point) != null);

Pointer<EC_KEY>? _p256(BoringArena arena, Uint8List point) {
  if (point.length != p256PointBytes || point.first != 4) return null;
  final key = EC_KEY_new_by_curve_name(NID_X9_62_prime256v1);
  _must(key != nullptr, 'EC_KEY_new_by_curve_name');
  arena.register(key, EC_KEY_free);
  if (EC_KEY_oct2key(key, arena.copyBytes(point), point.length, nullptr) != 1) {
    ERR_clear_error();
    return null;
  }
  return key;
}

/// The two numbers of a P-256 signature in DER, 32 bytes each, or null
/// where it is none.
Uint8List? p256Signature(Uint8List der) => BoringArena.using((arena) {
  final read = ECDSA_SIG_from_bytes(arena.copyBytes(der), der.length);
  if (read == nullptr) {
    ERR_clear_error();
    return null;
  }
  arena.register(read, ECDSA_SIG_free);
  final r = arena<Pointer<BIGNUM>>();
  final s = arena<Pointer<BIGNUM>>();
  ECDSA_SIG_get0(read, r, s);
  final out = arena<Uint8>(p256SignatureBytes);
  if (BN_bn2bin_padded(out, 32, r.value) != 1 ||
      BN_bn2bin_padded(out + 32, 32, s.value) != 1) {
    ERR_clear_error();
    return null;
  }
  return _copy(out, p256SignatureBytes);
});

/// What a passkey signs with.
enum PasskeyKind { es256, rs256 }

/// What the key of [spki], a SubjectPublicKeyInfo, signs with: P-256, or
/// RSA of 2048 to 4096 bits with the exponent 65537. It is null for any
/// other key and for any other writing of one.
PasskeyKind? passkeyKind(Uint8List spki) => BoringArena.using((arena) {
  final rest = arena.cbs(spki);
  final key = EVP_parse_public_key(rest);
  if (key == nullptr) {
    ERR_clear_error();
    return null;
  }
  arena.register(key, EVP_PKEY_free);
  final again = arena.cbb();
  if (rest.ref.len != 0 || EVP_marshal_public_key(again, key) != 1) {
    ERR_clear_error();
    return null;
  }
  final written = again.toBytes();
  if (written.length != spki.length) return null;
  for (final (at, byte) in written.indexed) {
    if (spki[at] != byte) return null;
  }
  switch (EVP_PKEY_id(key)) {
    case EVP_PKEY_EC:
      final curve = EC_GROUP_get_curve_name(
        EC_KEY_get0_group(EVP_PKEY_get0_EC_KEY(key)),
      );
      // A compressed point is a second writing, which is shorter.
      return curve == NID_X9_62_prime256v1 && spki.length == 91
          ? PasskeyKind.es256
          : null;
    case EVP_PKEY_RSA:
      final rsa = EVP_PKEY_get0_RSA(key);
      final bits = RSA_bits(rsa);
      return bits >= 2048 &&
              bits <= 4096 &&
              BN_is_word(RSA_get0_e(rsa), 65537) == 1
          ? PasskeyKind.rs256
          : null;
  }
  return null;
});
