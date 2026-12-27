// The first message of the vectors of RFC 9180 for the base mode with
// HKDF-SHA256 and AES-256-GCM, with DHKEM(P-256, HKDF-SHA256) and with
// DHKEM(X25519, HKDF-SHA256), from test-vectors.json of
// github.com/cfrg/draft-irtf-cfrg-hpke at
// 5f503c564da00b0687b3de75f1dfbdfc4079ad31.
import { expect, it } from "vitest";

import { concat, toBase64, type Bytes } from "./bytes";
import {
  aes256gcm,
  open,
  p256,
  seal,
  suite2,
  x25519,
  type Suite,
} from "./hpke";
import { reasonOf } from "./testing";

const hex = (text: string): Bytes => concat(Buffer.from(text, "hex"));

// What both vectors say alike.
const info = "4f6465206f6e2061204772656369616e2055726e";
const aad = "436f756e742d30";
const plain = "4265617574792069732074727574682c20747275746820626561757479";

type Vector = {
  suite: Suite;
  recipientPrivate: string;
  recipient: string;
  oncePrivate: string;
  enc: string;
  ciphertext: string;
};

const nist: Vector = {
  suite: suite2,
  recipientPrivate:
    "317f915db7bc629c48fe765587897e01e282d3e8445f79f27f65d031a88082b2",
  recipient:
    "04abc7e49a4c6b3566d77d0304addc6ed0e98512ffccf505e6a8e3eb25c685136f" +
    "853148544876de76c0f2ef99cdc3a05ccf5ded7860c7c021238f9e2073d2356c",
  oncePrivate:
    "90345e3a1d116c1dd39ae76d95ab858c142223a63e44f8f85318cfa91a84858e",
  enc:
    "04c06b4f6bebc7bb495cb797ab753f911aff80aefb86fd8b6fcc35525f3ab5f03e" +
    "0b21bd31a86c6048af3cb2d98e0d3bf01da5cc4c39ff5370d331a4f1f7d5a4e0",
  ciphertext:
    "58c61a45059d0c5704560e9d88b564a8b63f1364b8d1fcb3c4c6ddc1d2917424" +
    "65e902cd216f8908da49f8f96f",
};

const curve: Vector = {
  suite: { kem: x25519, aead: aes256gcm },
  recipientPrivate:
    "497b4502664cfea5d5af0b39934dac72242a74f8480451e1aee7d6a53320333d",
  recipient: "430f4b9859665145a6b1ba274024487bd66f03a2dd577d7753c68d7d7d00c00c",
  oncePrivate:
    "179d4b53b6365c45b600c4163b61d95cbc2f4d9e36f1695558dce265ab8bab11",
  enc: "6c93e09869df3402d7bf231bf540fadd35cd56be14f97178f0954db94b7fc256",
  ciphertext:
    "e5d84cd531cfb583096e7cfa9641bd3079cf3a91cda813c52deb5f512be99319" +
    "80a41de125a925cdad859d5b7a",
};

async function pair(
  suite: Suite,
  secret: string,
  own: string,
): Promise<CryptoKeyPair> {
  const { algorithm } = suite.kem;
  const bytes = hex(own);
  const isPoint = suite.kem === p256;
  const jwk = isPoint
    ? {
        kty: "EC",
        crv: "P-256",
        x: toBase64(bytes.slice(1, 33)),
        y: toBase64(bytes.slice(33)),
      }
    : { kty: "OKP", crv: "X25519", x: toBase64(bytes) };
  const privateKey = await crypto.subtle.importKey(
    "jwk",
    { ...jwk, d: toBase64(hex(secret)) },
    algorithm,
    false,
    ["deriveBits"],
  );
  const publicKey = await crypto.subtle.importKey(
    "raw",
    bytes,
    algorithm,
    true,
    [],
  );
  return { privateKey, publicKey };
}

it.each([
  ["P-256", nist],
  ["X25519", curve],
])("seals and opens as RFC 9180 does with %s", async (_, v) => {
  const once = await pair(v.suite, v.oncePrivate, v.enc);
  const sealed = await seal(
    v.suite,
    hex(v.recipient),
    hex(info),
    hex(plain),
    hex(aad),
    once,
  );
  expect(sealed.enc).toEqual(hex(v.enc));
  expect(sealed.ciphertext).toEqual(hex(v.ciphertext));
  const recipient = await pair(v.suite, v.recipientPrivate, v.recipient);
  const opened = await open(
    v.suite,
    recipient,
    sealed.enc,
    hex(info),
    sealed.ciphertext,
    hex(aad),
  );
  expect(opened).toEqual(hex(plain));
});

// A point of small order for X25519; for P-256 the point at infinity,
// a compressed point, and one that is not on the curve.
it.each([
  ["a point of small order", curve, "00".repeat(32)],
  ["infinity", nist, "00"],
  ["a compressed point", nist, "02" + nist.enc.slice(2, 66)],
  ["a point off the curve", nist, "04" + "00".repeat(64)],
])("refuses %s as enc", async (_, v, enc) => {
  const recipient = await pair(v.suite, v.recipientPrivate, v.recipient);
  const opening = () =>
    open(v.suite, recipient, hex(enc), hex(info), hex(v.ciphertext));
  expect(await reasonOf(opening)).toBe("open");
});
