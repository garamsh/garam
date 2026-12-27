// The first message of the vector of RFC 9180 for the base mode with
// DHKEM(X25519, HKDF-SHA256), HKDF-SHA256 and AES-256-GCM, from
// test-vectors.json of github.com/cfrg/draft-irtf-cfrg-hpke at
// 5f503c564da00b0687b3de75f1dfbdfc4079ad31.
import { expect, it } from "vitest";

import { concat, type Bytes } from "./bytes";
import { aes256gcm, open, seal } from "./hpke";
import { reasonOf } from "./testing";

const hex = (text: string): Bytes => concat(Buffer.from(text, "hex"));

const v = {
  info: "4f6465206f6e2061204772656369616e2055726e",
  recipientPrivate:
    "497b4502664cfea5d5af0b39934dac72242a74f8480451e1aee7d6a53320333d",
  oncePrivate:
    "179d4b53b6365c45b600c4163b61d95cbc2f4d9e36f1695558dce265ab8bab11",
  recipient: "430f4b9859665145a6b1ba274024487bd66f03a2dd577d7753c68d7d7d00c00c",
  enc: "6c93e09869df3402d7bf231bf540fadd35cd56be14f97178f0954db94b7fc256",
  aad: "436f756e742d30",
  plain: "4265617574792069732074727574682c20747275746820626561757479",
  ciphertext:
    "e5d84cd531cfb583096e7cfa9641bd3079cf3a91cda813c52deb5f512be99319" +
    "80a41de125a925cdad859d5b7a",
};

async function pair(secret: string, own: string): Promise<CryptoKeyPair> {
  const privateKey = await crypto.subtle.importKey(
    "pkcs8",
    hex("302e020100300506032b656e04220420" + secret),
    "X25519",
    false,
    ["deriveBits"],
  );
  const publicKey = await crypto.subtle.importKey(
    "raw",
    hex(own),
    "X25519",
    true,
    [],
  );
  return { privateKey, publicKey };
}

it("seals and opens as RFC 9180 does", async () => {
  const once = await pair(v.oncePrivate, v.enc);
  const sealed = await seal(
    aes256gcm,
    hex(v.recipient),
    hex(v.info),
    hex(v.plain),
    hex(v.aad),
    once,
  );
  expect(sealed.enc).toEqual(hex(v.enc));
  expect(sealed.ciphertext).toEqual(hex(v.ciphertext));
  const recipient = await pair(v.recipientPrivate, v.recipient);
  const opened = await open(
    aes256gcm,
    recipient,
    sealed.enc,
    hex(v.info),
    sealed.ciphertext,
    hex(v.aad),
  );
  expect(opened).toEqual(hex(v.plain));
});

it("refuses a point of small order", async () => {
  const recipient = await pair(v.recipientPrivate, v.recipient);
  const opening = () =>
    open(
      aes256gcm,
      recipient,
      new Uint8Array(32),
      hex(v.info),
      hex(v.ciphertext),
    );
  expect(await reasonOf(opening)).toBe("open");
});
