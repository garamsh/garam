import { fromBase64 } from "./bytes";
import { decode, sign, verify, VERSION, type Signed } from "./document";
import { importPublic, p256, x25519 } from "./hpke";
import { refuse } from "./refusal";
import { bytes, hash, int, list, obj, str, type Of } from "./shape";

/** HPKE with X25519, HKDF-SHA256 and ChaCha20-Poly1305. */
export const SUITE_CHACHA = 1;
/**
 * HPKE with P-256, HKDF-SHA256 and AES-256-GCM. A browser keeps such a
 * key where no script can export it (ADR-0468).
 */
export const SUITE_AES = 2;

/** How long a receiving key is given out, in milliseconds. */
export const KEY_LASTS = 7 * 24 * 60 * 60 * 1000;
/** How long its private half is kept after a newer one was made. */
export const KEY_KEPT = 8 * 24 * 60 * 60 * 1000;

const receivingKey = obj({ key: bytes, number: int, suites: list(int) });

const keyDocument = obj({
  account: str,
  at: int,
  device: hash,
  keys: list(receivingKey),
  sequence: int,
  v: int,
});

/** One receiving key and until when it is used. */
export type ReceivingKey = Of<typeof receivingKey>;
/** A device's signed receiving keys. */
export type KeyDocument = Of<typeof keyDocument>;

/** Whose key document is read: its ID and its two public parts. */
export type KeyOwner = { id: string; identityKey: string; suites: number[] };

/** Whether a number stands twice. */
export function repeated(numbers: number[]): boolean {
  return new Set(numbers).size !== numbers.length;
}

/** Signs a key document with the device's identity key. */
export function signKeyDocument(
  document: Omit<KeyDocument, "v">,
  identity: CryptoKey,
): Promise<Signed> {
  return sign("key-document", { ...document, v: VERSION }, identity);
}

/** The key that takes a suite, where there is one. */
export function keyFor(
  document: KeyDocument,
  suite: number,
): ReceivingKey | undefined {
  return document.keys.find((key) => key.suites.includes(suite));
}

/** Checks that a key document is the owner's device's, and reads it. */
export async function readKeyDocument(
  given: Signed,
  account: string,
  owner: KeyOwner,
): Promise<KeyDocument> {
  const d = decode(fromBase64(given.document), keyDocument);
  await verify("key-document", given, owner.identityKey);
  if (d.account !== account) refuse("account");
  if (d.device !== owner.id || d.sequence < 1 || d.keys.length > 4) {
    refuse("device");
  }
  for (const key of d.keys) {
    if (key.number < 1 || key.suites.length < 1) refuse("device");
    // Any 32 bytes are an X25519 key, and a browser may have no X25519,
    // so suite 1's is held to its length alone. A P-256 point is read.
    const length = fromBase64(key.key).length;
    if (key.suites.includes(SUITE_CHACHA) && length !== x25519.publicLength) {
      refuse("device");
    }
    if (key.suites.includes(SUITE_AES)) {
      await importPublic(p256, fromBase64(key.key)).catch(() =>
        refuse("device"),
      );
    }
  }
  const suites = d.keys.flatMap((key) => key.suites);
  if (repeated(suites) || repeated(d.keys.map((key) => key.number))) {
    refuse("device");
  }
  if (!owner.suites.every((suite) => suites.includes(suite))) refuse("device");
  return d;
}

/**
 * What `next` says, where it may take the place of `held`, the last one
 * taken of the device. The same document again is no change.
 */
export async function nextKeyDocument(
  held: Signed,
  next: Signed,
  account: string,
  owner: KeyOwner,
): Promise<KeyDocument> {
  const last = await readKeyDocument(held, account, owner);
  const d = await readKeyDocument(next, account, owner);
  if (d.sequence < last.sequence) refuse("sequence_low");
  if (d.sequence === last.sequence && held.document !== next.document) {
    refuse("sequence_same");
  }
  // Each key is one of the last document under its number, or has a
  // number higher than all of them.
  const highest = Math.max(0, ...last.keys.map((key) => key.number));
  const before = new Map(last.keys.map((key) => [key.number, key.key]));
  for (const key of d.keys) {
    const held = before.get(key.number);
    if (held === undefined ? key.number <= highest : held !== key.key) {
      refuse("device");
    }
  }
  return d;
}
