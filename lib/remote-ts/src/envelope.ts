// The envelope one word travels in (spec 8 and 9): sealing to a device,
// and opening in the order of the specification.
import { fromBase64, same, toBase64, type Bytes } from "./bytes";
import { hosts, type Device } from "./device";
import type { DeviceList } from "./device-list";
import { decode, encode, input, sign, verify, VERSION } from "./document";
import { open, seal, suite2, type Suite } from "./hpke";
import {
  keyFor,
  SUITE_AES,
  type KeyDocument,
  type ReceivingKey,
} from "./key-document";
import { CLOCK_TOLERANCE, Numbers, past, type Change } from "./numbers";
import { Refusal, refuse, type Reason } from "./refusal";
import {
  bytes,
  filledBytes,
  hash,
  int,
  members,
  obj,
  opt,
  str,
  type Of,
} from "./shape";
import { MAX_WORD, readWord, type Class, type Word } from "./word";

const head = obj({
  account: str,
  at: int,
  ciphertextHash: opt(hash),
  class: str,
  enc: opt(filledBytes),
  from: hash,
  key: int,
  list: hash,
  number: int,
  suite: int,
  to: hash,
  until: int,
  v: int,
});

/** What garam reads of an envelope, and what its sender signs. */
export type Head = Of<typeof head>;

/** One sealed word as it travels, its parts in base64url. */
export type Envelope = {
  head: string;
  signature: string;
  /** Left out where garam deleted it at the envelope's end. */
  ciphertext?: string;
};

const travelling = obj({
  head: bytes,
  signature: bytes,
  ciphertext: opt(bytes),
});

/**
 * Reads the object an envelope travels as. Its form is free: a member
 * that is not known is passed over.
 */
export function readEnvelope(text: string): Envelope {
  const { head: h, signature, ciphertext } = members(text);
  return travelling({
    head: h,
    signature,
    ...(ciphertext !== undefined && { ciphertext }),
  });
}

const BODY_SIZES = [1 << 10, 4 << 10, 16 << 10, 64 << 10];
const TAG = 16;

// How long an envelope of each class is worth something.
const LASTS: Record<string, number> = {
  kept: 7 * 24 * 60 * 60 * 1000,
  live: 2 * 60 * 1000,
  latest: 30 * 24 * 60 * 60 * 1000,
};

/** The end of an envelope of a class that is made at `at`. */
export function until(kind: Class, at: number): number {
  return at + LASTS[kind];
}

/**
 * The key to seal to a device with: the one of its newest key document
 * that takes suite 2, which every host names.
 */
export function chooseKey(device: Device, newest: KeyDocument): ReceivingKey {
  const key = device.suites.includes(SUITE_AES)
    ? keyFor(newest, SUITE_AES)
    : undefined;
  return key ?? refuse("suite");
}

function pad(word: Uint8Array): Bytes {
  const size = BODY_SIZES.find((n) => word.length <= n - 4);
  if (size === undefined || word.length > MAX_WORD) return refuse("size");
  const body = new Uint8Array(size);
  new DataView(body.buffer).setUint32(0, word.length);
  body.set(word, 4);
  return body;
}

// The word of a body that is padded as `pad` pads and no other way. A
// length past the body cuts to what there is, which pads otherwise.
function unpad(body: Bytes): Bytes {
  const length = new DataView(body.buffer, body.byteOffset).getUint32(0);
  const word = body.slice(4, 4 + length);
  if (!same(pad(word), body)) refuse("open");
  return word;
}

/** What a head holds before it is sealed. */
export type Unsealed = Omit<Head, "ciphertextHash" | "enc" | "v">;

/** Seals `word` to the public key under `unsealed` and signs it. */
export async function sealEnvelope(
  unsealed: Unsealed,
  word: Uint8Array,
  key: string,
  identity: CryptoKey,
): Promise<Required<Envelope>> {
  const body = pad(word);
  if (unsealed.suite !== SUITE_AES) refuse("suite");
  // Named one by one: a head that was read, sealed again, would else
  // bring its old `enc` and `ciphertextHash` into the info.
  const { account, at, from, list, number, suite, to } = unsealed;
  const bare = {
    account,
    at,
    class: unsealed.class,
    from,
    key: unsealed.key,
    list,
    number,
    suite,
    to,
    until: unsealed.until,
    v: VERSION,
  };
  const sealed = await seal(
    suite2,
    fromBase64(key),
    input("seal", encode(bare)),
    body,
  );
  const digest = await crypto.subtle.digest("SHA-256", sealed.ciphertext);
  const signed = await sign(
    "envelope",
    {
      ...bare,
      enc: toBase64(sealed.enc),
      ciphertextHash: toBase64(new Uint8Array(digest)),
    },
    identity,
  );
  return {
    head: signed.document,
    signature: signed.signature,
    ciphertext: toBase64(sealed.ciphertext),
  };
}

/** A head that has what one with its ciphertext has. */
export function readHead(
  document: string,
): Head & { enc: string; ciphertextHash: string } {
  const h = decode(fromBase64(document), head);
  if (h.enc === undefined || h.ciphertextHash === undefined) refuse("form");
  return { ...h, enc: h.enc, ciphertextHash: h.ciphertextHash };
}

/** Refuses a head whose times or number its class does not allow. */
export function checkTimes(h: Head, now: number): void {
  // A class that is not known lasts no time, so every end is too late.
  const most = Object.hasOwn(LASTS, h.class) ? LASTS[h.class] : 0;
  if (h.number < 1) refuse("class");
  if (h.until === 0 && h.class !== "latest") refuse("class");
  if (h.until !== 0 && (h.until <= h.at || h.until - h.at > most)) {
    refuse("class");
  }
  if (h.at > now + CLOCK_TOLERANCE) refuse("clock");
  if (h.until !== 0 && past(h.until, now)) refuse("ended");
}

/** A device that opens what is sealed to it. */
export type Recipient = {
  account: string;
  self: string;
  list: DeviceList;
  /** The receiving key pair of a number, where the device has it. */
  key(number: number): CryptoKeyPair | undefined;
  /** What is kept of a sender. */
  numbers(from: string): Numbers | undefined;
  /**
   * The suites it opens, suite 2 alone where left out. The tests add
   * suite 1, which no browser has.
   */
  suites?: ReadonlyMap<number, Suite>;
};

const browser: ReadonlyMap<number, Suite> = new Map([[SUITE_AES, suite2]]);

/**
 * An envelope that was opened. Its number is used, also where the word
 * is refused: `change` is stored whatever `refused` says.
 */
export type Taken = {
  head: Head;
  /** The word's ID, where one could be read. */
  id?: string;
  change: Change;
} & ({ word: Word; refused?: never } | { word?: never; refused: Reason });

// The checks an envelope and a head alone have alike, up to the suite.
async function check(r: Recipient, e: Envelope) {
  const h = readHead(e.head);
  if (h.account !== r.account || h.to !== r.self) refuse("recipient");
  const from = r.list.reachable(h.from) ?? refuse("sender");
  const self = r.list.device(r.self) ?? refuse("recipient");
  if (!hosts(from.role) && !hosts(self.role)) refuse("role");
  await verify(
    "envelope",
    { document: e.head, signature: e.signature },
    from.identityKey,
  );
  if (!r.list.has(h.list)) refuse("list_unknown");
  const suite = (r.suites ?? browser).get(h.suite);
  if (!suite || !self.suites.includes(h.suite)) return refuse("suite");
  return { h, from, self, suite };
}

/**
 * Checks `e` in the order of the specification and opens it, by the
 * clock `now` in milliseconds. Where it throws, the envelope is dropped
 * and nothing is stored.
 *
 * Else the caller stores in one transaction the change, what the word
 * did, and for a kept word the receipt, beside the row of its number.
 * Once that is stored it applies the change to the numbers, and only
 * then opens the next envelope of that sender.
 */
export async function openEnvelope(
  r: Recipient,
  e: Envelope,
  now: number,
): Promise<Taken> {
  const ciphertext = fromBase64(e.ciphertext ?? "");
  if (!BODY_SIZES.includes(ciphertext.length - TAG)) refuse("size");
  const { h, from, self, suite } = await check(r, e);
  const digest = await crypto.subtle.digest("SHA-256", ciphertext);
  if (toBase64(new Uint8Array(digest)) !== h.ciphertextHash) {
    refuse("ciphertext");
  }
  checkTimes(h, now);
  const numbers = r.numbers(h.from) ?? new Numbers();
  const change = numbers.change();
  if (h.class === "live" || h.class === "latest") {
    if (h.number <= numbers.marks[h.class]) refuse("seen");
    change.marks[h.class] = h.number;
  }
  const pair = r.key(h.key);
  // A number of the other agreement is no key of this suite.
  if (!pair || pair.privateKey.algorithm.name !== suite.kem.algorithm.name) {
    refuse("key");
  }
  const { enc, ciphertextHash, ...bare } = h;
  void ciphertextHash;
  const body = await open(
    suite,
    pair,
    fromBase64(enc),
    input("seal", encode(bare)),
    ciphertext,
  );
  const read = readWord(unpad(body), h.class, from, self);
  let refused = read.refused;
  if (h.class === "kept") {
    refused = numbers.take(change, h.number, h.until, read.id) ?? refused;
  }
  change.marks.received = Math.max(
    change.marks.received,
    read.marks?.received ?? 0,
  );
  numbers.settle(change, read.marks?.oldest ?? 0, now);
  const taken = { head: h, id: read.id, change };
  return refused === undefined && read.word
    ? { ...taken, word: read.word }
    : { ...taken, refused: refused ?? "word" };
}

/**
 * Checks the head of a kept envelope whose ciphertext garam deleted,
 * and answers the change that ends its number. It is the only way to
 * end one but the oldest number a word names.
 */
export async function endedEnvelope(
  r: Recipient,
  e: Envelope,
  now: number,
): Promise<{ head: Head; change: Change }> {
  if (e.ciphertext) refuse("size");
  const { h } = await check(r, e);
  if (h.class !== "kept") refuse("class");
  try {
    checkTimes(h, now);
    refuse("not_ended");
  } catch (error) {
    if (!(error instanceof Refusal) || error.reason !== "ended") throw error;
  }
  const numbers = r.numbers(h.from) ?? new Numbers();
  const change = numbers.change();
  numbers.end(change, h.number, h.until);
  numbers.settle(change, 0, now);
  return { head: h, change };
}

/**
 * The time to write into the next envelope to a recipient, where `last`
 * is that of the one before. `again` says that the clock had been
 * wrong: every kept envelope that was not taken, and the last erase,
 * are then sealed anew.
 */
export function nextAt(
  last: number,
  now: number,
): { at: number; again: boolean } {
  if (last > now + CLOCK_TOLERANCE) return { at: now, again: true };
  return { at: last >= now ? last + 1 : now, again: false };
}
