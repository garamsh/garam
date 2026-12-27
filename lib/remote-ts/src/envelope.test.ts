import { createCipheriv, createDecipheriv } from "node:crypto";
import { describe, expect, it } from "vitest";

import { concat, fromBase64, toBase64, type Bytes } from "./bytes";
import { deviceId } from "./device";
import { DeviceList } from "./device-list";
import type { Signed } from "./document";
import {
  endedEnvelope,
  openEnvelope,
  type Envelope,
  type Recipient,
} from "./envelope";
import { p256, suite2, x25519, type Aead } from "./hpke";
import type { KeyDocument } from "./key-document";
import { Numbers } from "./numbers";
import { reasonOf, vectors } from "./testing";

// Suite 1's cipher, which no browser has: it is here so that every case
// runs through the same checks.
const chacha: Aead = {
  id: 3,
  keyLength: 32,
  async seal(key, nonce, plain, aad) {
    const c = createCipheriv("chacha20-poly1305", key, nonce, {
      authTagLength: 16,
    });
    c.setAAD(aad, { plaintextLength: plain.length });
    const sealed = [c.update(plain), c.final(), c.getAuthTag()];
    return concat(...sealed);
  },
  async open(key, nonce, sealed, aad) {
    const c = createDecipheriv("chacha20-poly1305", key, nonce, {
      authTagLength: 16,
    });
    const plain = sealed.subarray(0, -16);
    c.setAAD(aad, { plaintextLength: plain.length });
    c.setAuthTag(sealed.subarray(-16));
    return concat(c.update(plain), c.final());
  },
};

const b64 = (text: string): Bytes => fromBase64(text);

// A key pair from raw private bytes, as a test alone reads them. The
// public half is that of the key document that names the number.
async function keyPair(
  secret: string,
  key: string,
  suite: number,
): Promise<CryptoKeyPair> {
  const bytes = b64(key);
  const [algorithm, jwk] =
    suite === 2
      ? [
          p256.algorithm,
          {
            kty: "EC",
            crv: "P-256",
            x: toBase64(bytes.slice(1, 33)),
            y: toBase64(bytes.slice(33)),
          },
        ]
      : [x25519.algorithm, { kty: "OKP", crv: "X25519", x: key }];
  const privateKey = await crypto.subtle.importKey(
    "jwk",
    { ...jwk, d: secret },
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

// The private keys of a device, by the number its newest key document
// in the entries gives each.
async function keysOf(
  entries: Signed[],
  of: string,
  secrets: Record<string, string> = {},
): Promise<Map<number, CryptoKeyPair>> {
  const pairs = new Map<number, CryptoKeyPair>();
  for (const entry of entries) {
    const { device } = read(entry.document) as {
      device: string | { identityKey: string; keyDocument: Signed };
    };
    if (typeof device !== "object") continue;
    if ((await deviceId(device.identityKey)) !== of) continue;
    const { keys } = read(device.keyDocument.document) as KeyDocument;
    for (const { key, number, suites } of keys) {
      const secret = secrets[number];
      if (secret) {
        pairs.set(number, await keyPair(secret, key, suites[0]));
      }
    }
  }
  return pairs;
}

function read(document: string): unknown {
  return JSON.parse(new TextDecoder().decode(b64(document)));
}

type Case = {
  name: string;
  to: string;
  now: number;
  highest?: number;
  envelope: Envelope;
  word?: string;
  refused?: string;
};

type Vectors = {
  account: string;
  keys: Record<string, Record<string, string>>;
  entries: Signed[];
  leaving: Signed;
  cases: Case[];
  ended: Case[];
};

const file = vectors<Vectors>("envelopes.json");

async function recipient(c: Case, asked: () => void): Promise<Recipient> {
  const list = await DeviceList.read(file.account, file.entries, [
    file.leaving,
  ]);
  const pairs = await keysOf(file.entries, c.to, file.keys[c.to]);
  return {
    account: file.account,
    self: c.to,
    list,
    suites: new Map([
      [1, { kem: x25519, aead: chacha }],
      [2, suite2],
    ]),
    key(number) {
      asked();
      return pairs.get(number);
    },
    numbers: () => {
      const high = c.highest ?? 0;
      return new Numbers({
        through: high,
        known: c.highest === undefined ? 1 : 0,
        live: high,
        latest: high,
        received: 0,
      });
    },
  };
}

describe("envelopes.json", () => {
  it.each(file.cases)("$name", async (c) => {
    let asked = false;
    const r = await recipient(c, () => (asked = true));
    const inside = c.refused === "word" || c.refused === "unknown_word";
    if (c.refused && !inside) {
      const open = () => openEnvelope(r, c.envelope, c.now);
      expect(await reasonOf(open)).toBe(c.refused);
      // A key is asked for once everything before it held.
      if (c.refused !== "ended") {
        expect(asked).toBe(["key", "open"].includes(c.refused));
      }
      return;
    }
    const taken = await openEnvelope(r, c.envelope, c.now);
    expect(taken.refused).toBe(c.refused);
    const used = {
      kept: taken.change.marks.through,
      live: taken.change.marks.live,
      latest: taken.change.marks.latest,
    }[taken.head.class];
    expect(used).toBe(taken.head.number);
    if (taken.word) {
      expect(taken.word).toEqual(JSON.parse(c.word!));
      expect(taken.id).toBe(taken.word.id);
    }
  });

  it.each(file.ended)("ended: $name", async (c) => {
    const r = await recipient(c, () => {});
    const end = () => endedEnvelope(r, c.envelope, c.now);
    if (c.refused) {
      expect(await reasonOf(end)).toBe(c.refused);
      return;
    }
    const { head, change } = await end();
    expect(head.number).toBe(1);
    expect(change.marks.through).toBe(1);
  });
});
