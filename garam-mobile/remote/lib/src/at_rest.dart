/// Sealing what a device keeps for itself, by the AEAD the envelopes use.
library;

import 'dart:typed_data';

import 'boringssl.dart';

/// The bytes of the key of [sealAtRest].
const atRestKeyBytes = 32;

/// [plain] sealed under [key] and bound to [bound], the nonce first.
Uint8List sealAtRest(Uint8List key, Uint8List bound, Uint8List plain) {
  final nonce = randomBytes(aeadNonceBytes);
  return Uint8List.fromList([...nonce, ...aeadSeal(key, nonce, bound, plain)]);
}

/// Null where [sealed] is not what [key] sealed under [bound].
Uint8List? openAtRest(Uint8List key, Uint8List bound, Uint8List sealed) {
  if (sealed.length < aeadNonceBytes) return null;
  return aeadOpen(
    key,
    sealed.sublist(0, aeadNonceBytes),
    bound,
    sealed.sublist(aeadNonceBytes),
  );
}
