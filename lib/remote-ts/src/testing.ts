import { readFileSync } from "node:fs";

import { toBase64 } from "./bytes";
import { generatePair, x25519 } from "./hpke";
import type { ReceivingKey } from "./key-document";
import { publicKey } from "./keys";
import { Refusal } from "./refusal";

/** A file of the specification's test vectors. */
export function vectors<T>(name: string): T {
  const path = new URL(
    `../../../specs/remote-devices/vectors/${name}`,
    import.meta.url,
  );
  return JSON.parse(readFileSync(path, "utf8")) as T;
}

/** The reason something was refused with, "" where it was taken. */
export async function reasonOf(run: () => unknown): Promise<string> {
  try {
    await run();
    return "";
  } catch (error) {
    if (error instanceof Refusal) return error.reason;
    throw error;
  }
}

/** The two receiving keys of a host, whose suite 2 key is `pair`. */
export async function hostKeys(pair: CryptoKeyPair): Promise<ReceivingKey[]> {
  const first = await generatePair(x25519);
  const raw = await crypto.subtle.exportKey("raw", first.publicKey);
  return [
    { key: toBase64(new Uint8Array(raw)), number: 1, suites: [1] },
    { key: await publicKey(pair), number: 2, suites: [2] },
  ];
}
