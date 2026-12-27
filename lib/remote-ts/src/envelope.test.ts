import { createCipheriv, createDecipheriv } from "node:crypto";
import { describe, expect, it } from "vitest";

import { concat, fromBase64, type Bytes } from "./bytes";
import { DeviceList } from "./device-list";
import type { Signed } from "./document";
import {
  endedEnvelope,
  openEnvelope,
  type Envelope,
  type Recipient,
} from "./envelope";
import { aes256gcm, type Aead } from "./hpke";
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

// X25519 keys from raw private bytes, as a test alone reads them: a
// private key's public half is what it gives with the base point.
async function keyPair(secret: Bytes): Promise<CryptoKeyPair> {
  const privateKey = await crypto.subtle.importKey(
    "pkcs8",
    concat(Buffer.from("302e020100300506032b656e04220420", "hex"), secret),
    "X25519",
    false,
    ["deriveBits"],
  );
  const base = new Uint8Array(32);
  base[0] = 9;
  const point = await crypto.subtle.importKey("raw", base, "X25519", true, []);
  const own = await crypto.subtle.deriveBits(
    { name: "X25519", public: point },
    privateKey,
    256,
  );
  const publicKey = await crypto.subtle.importKey(
    "raw",
    own,
    "X25519",
    true,
    [],
  );
  return { privateKey, publicKey };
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
  keys: Record<string, string>;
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
  const secret = file.keys[c.to];
  const pair = secret ? await keyPair(fromBase64(secret)) : undefined;
  return {
    account: file.account,
    self: c.to,
    list,
    ciphers: new Map([
      [1, chacha],
      [2, aes256gcm],
    ]),
    key(number) {
      asked();
      return number === 1 ? pair : undefined;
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
