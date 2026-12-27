// HPKE (RFC 9180) in its base mode with DHKEM(X25519, HKDF-SHA256) and
// HKDF-SHA256, one message to a context, assembled from WebCrypto calls
// (ADR-0457 §8).
import { concat, utf8, type Bytes } from "./bytes";
import { refuse } from "./refusal";

/** The cipher of a suite, in which alone the suites differ. */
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

const KEM = 0x0020;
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
  own: CryptoKey,
  other: Bytes,
  enc: Bytes,
  recipient: Bytes,
): Promise<Bytes> {
  const peer = await crypto.subtle.importKey("raw", other, "X25519", false, []);
  const algorithm = { name: "X25519", public: peer };
  const dh = new Uint8Array(
    await crypto.subtle.deriveBits(algorithm, own, 256),
  );
  // RFC 9180 §7.1.4: a point of small order gives all zeros.
  if (dh.every((byte) => byte === 0)) refuse("open");
  const kem = kdf(concat(utf8("KEM"), two(KEM)));
  const prk = await kem.extract(none, "eae_prk", dh);
  return kem.expand(prk, "shared_secret", concat(enc, recipient), 32);
}

async function schedule(aead: Aead, secretOfKem: Bytes, info: Bytes) {
  const suite = concat(utf8("HPKE"), two(KEM), two(KDF), two(aead.id));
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
  aead: Aead,
  recipient: Bytes,
  info: Bytes,
  plain: Bytes,
  aad: Bytes = none,
  once?: CryptoKeyPair,
): Promise<{ enc: Bytes; ciphertext: Bytes }> {
  const pair =
    once ??
    ((await crypto.subtle.generateKey("X25519", false, [
      "deriveBits",
    ])) as CryptoKeyPair);
  const enc = await raw(pair.publicKey);
  let secret: Bytes;
  try {
    secret = await shared(pair.privateKey, recipient, enc, recipient);
  } catch {
    // A key that gives no shared secret is as no suite (spec 4.3).
    return refuse("suite");
  }
  const { key, nonce } = await schedule(aead, secret, info);
  return { enc, ciphertext: await aead.seal(key, nonce, plain, aad) };
}

/** Opens a message sealed to this key pair, or refuses with `open`. */
export async function open(
  aead: Aead,
  recipient: CryptoKeyPair,
  enc: Bytes,
  info: Bytes,
  ciphertext: Bytes,
  aad: Bytes = none,
): Promise<Bytes> {
  try {
    const own = await raw(recipient.publicKey);
    const secret = await shared(recipient.privateKey, enc, enc, own);
    const { key, nonce } = await schedule(aead, secret, info);
    return await aead.open(key, nonce, ciphertext, aad);
  } catch {
    return refuse("open");
  }
}
