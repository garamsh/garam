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
import { aad, info, p256Vector, plain } from "./rfc9180-p256";
import { reasonOf } from "./testing";

const hex = (text: string): Bytes => concat(Buffer.from(text, "hex"));

type Vector = {
  suite: Suite;
  recipientPrivate: string;
  recipient: string;
  oncePrivate: string;
  enc: string;
  ciphertext: string;
};

const nist: Vector = { suite: suite2, ...p256Vector };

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
