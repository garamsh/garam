import { toBase64 } from "./bytes";

/**
 * The private keys of one browser, none of which a script can read
 * (ADR-0457 §8). IndexedDB stores them as they are.
 */
export type DeviceKeys = {
  identity: CryptoKeyPair;
  receiving: CryptoKeyPair;
};

/** A new device's keys; neither private key can be exported. */
export async function generateDeviceKeys(): Promise<DeviceKeys> {
  const identity = await crypto.subtle.generateKey(
    { name: "ECDSA", namedCurve: "P-256" },
    false,
    ["sign", "verify"],
  );
  const receiving = await crypto.subtle.generateKey("X25519", false, [
    "deriveBits",
  ]);
  return { identity, receiving: receiving as CryptoKeyPair };
}

/** A public key as the documents write it. */
export async function publicKey(pair: CryptoKeyPair): Promise<string> {
  const raw = await crypto.subtle.exportKey("raw", pair.publicKey);
  return toBase64(new Uint8Array(raw));
}
