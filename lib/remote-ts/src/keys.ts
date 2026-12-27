import { toBase64 } from "./bytes";

/**
 * One receiving key of this browser. A new one is made each `KEY_LASTS`
 * and the one before it is kept until `KEY_KEPT` after that (spec 4.3).
 */
export type ReceivingPair = {
  /** What names the key in a key document and in a head. */
  number: number;
  pair: CryptoKeyPair;
  madeAt: number;
  /** When a newer one was made, where one was. */
  replacedAt?: number;
};

/**
 * The private keys of one browser, none of which a script can read
 * (ADR-0457 §8). IndexedDB stores them as they are.
 */
export type DeviceKeys = {
  identity: CryptoKeyPair;
  receiving: ReceivingPair[];
};

/** A new receiving key, whose private half cannot be exported. */
export async function generateReceivingKey(
  number: number,
  now: number,
): Promise<ReceivingPair> {
  const pair = await crypto.subtle.generateKey("X25519", false, ["deriveBits"]);
  return { number, pair: pair as CryptoKeyPair, madeAt: now };
}

/** A new device's keys; neither private key can be exported. */
export async function generateDeviceKeys(now: number): Promise<DeviceKeys> {
  const identity = await crypto.subtle.generateKey(
    { name: "ECDSA", namedCurve: "P-256" },
    false,
    ["sign", "verify"],
  );
  return { identity, receiving: [await generateReceivingKey(1, now)] };
}

/** A public key as the documents write it. */
export async function publicKey(pair: CryptoKeyPair): Promise<string> {
  const raw = await crypto.subtle.exportKey("raw", pair.publicKey);
  return toBase64(new Uint8Array(raw));
}
