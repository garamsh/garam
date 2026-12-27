// HPKE (RFC 9180) in its base mode with HKDF-SHA256, one message to a
// context, assembled from WebCrypto calls (ADR-0457 §8, ADR-0468).
import { concat, utf8, type Bytes } from "./bytes";
import { isP256Point } from "./p256";
import { refuse } from "./refusal";

/** The key agreement of a suite. */
export type Kem = {
  /** Its number in RFC 9180. */
  id: number;
  algorithm: { name: "X25519" } | { name: "ECDH"; namedCurve: "P-256" };
  /** How many bytes a public key and `enc` are. */
  publicLength: number;
};

/** DHKEM(X25519, HKDF-SHA256), the agreement of suite 1. */
export const x25519: Kem = {
  id: 0x0020,
  algorithm: { name: "X25519" },
  publicLength: 32,
};

/** DHKEM(P-256, HKDF-SHA256), the agreement of suite 2. */
export const p256: Kem = {
  id: 0x0010,
  algorithm: { name: "ECDH", namedCurve: "P-256" },
  publicLength: 65,
};

/** The cipher of a suite. */
export type Aead = {
  /** Its number in RFC 9180. */
  id: number;
  keyLength: number;
  seal(key: Bytes, nonce: Bytes, plain: Bytes, aad: Bytes): Promise<Bytes>;
  open(key: Bytes, nonce: Bytes, sealed: Bytes, aad: Bytes): Promise<Bytes>;
};

/** AES-256-GCM, the cipher of suite 2. */
export const aes256gcm: Aead = {
  id: 2,
  keyLength: 32,
  seal: (key, nonce, plain, aad) => aes("encrypt", key, nonce, plain, aad),
  open: (key, nonce, sealed, aad) => aes("decrypt", key, nonce, sealed, aad),
};

/** What one suite is made of; the KDF is the same in all. */
export type Suite = { kem: Kem; aead: Aead };

/** Suite 2, which alone a browser has. */
export const suite2: Suite = { kem: p256, aead: aes256gcm };

/**
 * Reads a public key of an agreement. A P-256 one is held to the curve
 * here, before an engine is given it.
 */
export async function importPublic(kem: Kem, raw: Bytes): Promise<CryptoKey> {
  const holds =
    kem.algorithm.name === "ECDH"
      ? isP256Point(raw)
      : raw.length === kem.publicLength;
  if (!holds) throw new Error("not a public key of this agreement");
  return crypto.subtle.importKey("raw", raw, kem.algorithm, false, []);
}

/** A new pair of an agreement, whose private half cannot be exported. */
export async function generatePair(kem: Kem): Promise<CryptoKeyPair> {
  const pair = await crypto.subtle.generateKey(kem.algorithm, false, [
    "deriveBits",
  ]);
  return pair as CryptoKeyPair;
}

async function aes(
  use: "encrypt" | "decrypt",
  key: Bytes,
  nonce: Bytes,
  data: Bytes,
  additionalData: Bytes,
): Promise<Bytes> {
  const k = await crypto.subtle.importKey("raw", key, "AES-GCM", false, [use]);
  const params = { name: "AES-GCM", iv: nonce, additionalData };
  return new Uint8Array(await crypto.subtle[use](params, k, data));
}

const KDF = 0x0001;
const NONCE = 12;
const version = utf8("HPKE-v1");
const none = new Uint8Array(0);

function two(n: number): Bytes {
  return new Uint8Array([n >> 8, n & 0xff]);
}

async function hmac(key: Bytes, data: Bytes): Promise<Bytes> {
  const algorithm = { name: "HMAC", hash: "SHA-256" };
  const k = await crypto.subtle.importKey("raw", key, algorithm, false, [
    "sign",
  ]);
  return new Uint8Array(await crypto.subtle.sign("HMAC", k, data));
}

// The labelled extract and expand of one suite ID. WebCrypto's HKDF
// does both steps in one call, so each is an HMAC here.
function kdf(suite: Bytes) {
  return {
    extract(salt: Bytes, label: string, ikm: Bytes): Promise<Bytes> {
      // HMAC takes no empty key; 32 zero bytes are the same key to it.
      return hmac(
        salt.length > 0 ? salt : new Uint8Array(32),
        concat(version, suite, utf8(label), ikm),
      );
    },
    async expand(
      prk: Bytes,
      label: string,
      info: Bytes,
      length: number,
    ): Promise<Bytes> {
      const labeled = concat(two(length), version, suite, utf8(label), info);
      // No length here is above one block of the hash.
      const block = await hmac(prk, concat(labeled, new Uint8Array([1])));
      return block.slice(0, length);
    },
  };
}

async function shared(
  kem: Kem,
  own: CryptoKey,
  other: Bytes,
  enc: Bytes,
  recipient: Bytes,
): Promise<Bytes> {
  const peer = await importPublic(kem, other);
  const algorithm = { name: kem.algorithm.name, public: peer };
  const dh = new Uint8Array(
    await crypto.subtle.deriveBits(algorithm, own, 256),
  );
  // RFC 9180 §7.1.4: an X25519 point of small order gives all zeros.
  // A P-256 point is checked as it is read.
  if (kem === x25519 && dh.every((byte) => byte === 0)) refuse("open");
  const labelled = kdf(concat(utf8("KEM"), two(kem.id)));
  const prk = await labelled.extract(none, "eae_prk", dh);
  return labelled.expand(prk, "shared_secret", concat(enc, recipient), 32);
}

async function schedule({ kem, aead }: Suite, secretOfKem: Bytes, info: Bytes) {
  const suite = concat(utf8("HPKE"), two(kem.id), two(KDF), two(aead.id));
  const hpke = kdf(suite);
  const context = concat(
    new Uint8Array([0]),
    await hpke.extract(none, "psk_id_hash", none),
    await hpke.extract(none, "info_hash", info),
  );
  const secret = await hpke.extract(secretOfKem, "secret", none);
  return {
    key: await hpke.expand(secret, "key", context, aead.keyLength),
    nonce: await hpke.expand(secret, "base_nonce", context, NONCE),
  };
}

async function raw(key: CryptoKey): Promise<Bytes> {
  return new Uint8Array(await crypto.subtle.exportKey("raw", key));
}

/**
 * Seals one message to a public key. `once` is the key pair of this
 * message alone, and is given only where a vector names it.
 */
export async function seal(
  suite: Suite,
  recipient: Bytes,
  info: Bytes,
  plain: Bytes,
  aad: Bytes = none,
  once?: CryptoKeyPair,
): Promise<{ enc: Bytes; ciphertext: Bytes }> {
  const pair = once ?? (await generatePair(suite.kem));
  const enc = await raw(pair.publicKey);
  let secret: Bytes;
  try {
    secret = await shared(
      suite.kem,
      pair.privateKey,
      recipient,
      enc,
      recipient,
    );
  } catch {
    // A key that gives no shared secret is as no suite (spec 4.3).
    return refuse("suite");
  }
  const { key, nonce } = await schedule(suite, secret, info);
  return { enc, ciphertext: await suite.aead.seal(key, nonce, plain, aad) };
}

/** Opens a message sealed to this key pair, or refuses with `open`. */
export async function open(
  suite: Suite,
  recipient: CryptoKeyPair,
  enc: Bytes,
  info: Bytes,
  ciphertext: Bytes,
  aad: Bytes = none,
): Promise<Bytes> {
  try {
    const own = await raw(recipient.publicKey);
    const secret = await shared(suite.kem, recipient.privateKey, enc, enc, own);
    const { key, nonce } = await schedule(suite, secret, info);
    return await suite.aead.open(key, nonce, ciphertext, aad);
  } catch {
    return refuse("open");
  }
}
