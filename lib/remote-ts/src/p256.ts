// The check that bytes are a public key on P-256. WebCrypto does not
// make it in every engine, and one computation with a private key and
// a point off the curve can give away what the key is. What is checked
// is public, so the time it takes may tell anything.

// The field's prime and the curve's b (SEC 2, secp256r1). The curve
// has a prime order, so every point on it is in the group.
// Numbers are written by calls, for who builds for older than ES2020.
const p = BigInt(
  "0xffffffff00000001000000000000000000000000ffffffffffffffffffffffff",
);
const b = BigInt(
  "0x5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b",
);
const three = BigInt(3);

function number(bytes: Uint8Array): bigint {
  return bytes.reduce(
    (sum, byte) => (sum << BigInt(8)) | BigInt(byte),
    BigInt(0),
  );
}

/**
 * Whether raw is the uncompressed form of a point of P-256. The point
 * at infinity has no such form.
 */
export function isP256Point(raw: Uint8Array): boolean {
  if (raw.length !== 65 || raw[0] !== 4) return false;
  const x = number(raw.subarray(1, 33));
  const y = number(raw.subarray(33));
  if (x >= p || y >= p) return false;
  return (y * y - (x * x * x - three * x + b)) % p === BigInt(0);
}
