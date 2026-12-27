// What browser/keys.mjs runs in a page: it makes a device's keys and
// keeps them in IndexedDB, and in a later run of the browser uses what
// it reads back.
import { concat, toBase64, utf8, type Bytes } from "../src/bytes";
import { deviceId } from "../src/device";
import { suite2, open, seal } from "../src/hpke";
import { readKeyDocument, signKeyDocument } from "../src/key-document";
import { generateDeviceKeys, publicKey } from "../src/keys";
import { aad, info, p256Vector, plain } from "../src/rfc9180-p256";

const PLAIN = "what was sealed before the browser closed";
const ECDSA = { name: "ECDSA", hash: "SHA-256" };

// Each key is kept by a name of its own, so that one an engine loses
// is named. copy is the key of the copy of the chats (ADR-0457 §8).
const NAMES = ["identity", "receiving", "copy"] as const;

type Kept = {
  publicKeys: string[];
  signature: ArrayBuffer;
  sealed: { enc: Uint8Array; ciphertext: Uint8Array };
  copied: { iv: Uint8Array<ArrayBuffer>; data: ArrayBuffer };
};

function done<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function store(mode: IDBTransactionMode) {
  const opening = indexedDB.open("keys", 1);
  opening.onupgradeneeded = () => opening.result.createObjectStore("kept");
  const db = await done(opening);
  const transaction = db.transaction("kept", mode);
  const finished = new Promise<void>((resolve, reject) => {
    transaction.oncomplete = () => resolve();
    transaction.onabort = () => reject(transaction.error);
  });
  return { kept: transaction.objectStore("kept"), finished };
}

// The names whose key is not read back as it was stored.
async function lost(): Promise<string[]> {
  const { kept, finished } = await store("readonly");
  const read = await Promise.all(NAMES.map((name) => done(kept.get(name))));
  await finished;
  return NAMES.filter((_, i) => {
    const one = read[i] as CryptoKeyPair | CryptoKey | null | undefined;
    if (!one) return true;
    return "privateKey" in one ? !one.privateKey || !one.publicKey : !one.type;
  });
}

function hex(text: string): Bytes {
  const pairs = text.match(/../g)!;
  return concat(new Uint8Array(pairs.map((pair) => parseInt(pair, 16))));
}

// What the engine reads of others, where what it seals itself proves
// only that it agrees with itself: a published message opens, and the
// library computes nothing with a point off the curve.
async function published() {
  const algorithm = { name: "ECDH", namedCurve: "P-256" };
  const own = hex(p256Vector.recipient);
  const privateKey = await crypto.subtle.importKey(
    "jwk",
    {
      kty: "EC",
      crv: "P-256",
      x: toBase64(own.slice(1, 33)),
      y: toBase64(own.slice(33)),
      d: toBase64(hex(p256Vector.recipientPrivate)),
    },
    algorithm,
    false,
    ["deriveBits"],
  );
  const publicKey = await crypto.subtle.importKey(
    "raw",
    own,
    algorithm,
    true,
    [],
  );
  const opened = await open(
    suite2,
    { privateKey, publicKey },
    hex(p256Vector.enc),
    hex(info),
    hex(p256Vector.ciphertext),
    hex(aad),
  );
  const off = new Uint8Array(65);
  off[0] = 4;
  // What this engine does with it by itself, to be read in the log.
  const engineRefuses = await crypto.subtle
    .importKey("raw", off, algorithm, false, [])
    .then(
      () => false,
      () => true,
    );
  const derive = crypto.subtle.deriveBits.bind(crypto.subtle);
  let derived = 0;
  crypto.subtle.deriveBits = (...args) => {
    derived++;
    return derive(...args);
  };
  const openRefused = await open(
    suite2,
    { privateKey, publicKey },
    off,
    hex(info),
    hex(p256Vector.ciphertext),
    hex(aad),
  ).then(
    () => false,
    () => derived === 0,
  );
  crypto.subtle.deriveBits = derive;
  return {
    opensPublished: opened.join() === hex(plain).join(),
    engineRefuses,
    openRefused,
    documentRefused: await refusesDocument(off),
  };
}

// Whether a key document that hands out this key for suite 2 is refused.
async function refusesDocument(key: Uint8Array) {
  const { identity } = await generateDeviceKeys(0);
  const identityKey = await publicKey(identity);
  const id = await deviceId(identityKey);
  const signed = await signKeyDocument(
    {
      account: "a",
      at: 0,
      device: id,
      keys: [{ key: toBase64(key), number: 1, suites: [2] }],
      sequence: 1,
    },
    identity.privateKey,
  );
  const owner = { id, identityKey, suites: [2] };
  return readKeyDocument(signed, "a", owner).then(
    () => false,
    (refused) => (refused as { reason?: string }).reason === "device",
  );
}

async function make() {
  const keys = await generateDeviceKeys(Date.now());
  const copy = await crypto.subtle.generateKey(
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt", "decrypt"],
  );
  const publicKeys = await Promise.all(
    [keys.identity, keys.receiving[0].pair].map(publicKey),
  );
  const raw = await crypto.subtle.exportKey(
    "raw",
    keys.receiving[0].pair.publicKey,
  );
  const sealed = await seal(
    suite2,
    new Uint8Array(raw),
    utf8("info"),
    utf8(PLAIN),
  );
  const signature = await crypto.subtle.sign(
    ECDSA,
    keys.identity.privateKey,
    utf8(PLAIN),
  );
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt(
    { name: "AES-GCM", iv },
    copy,
    utf8(PLAIN),
  );
  const one: Kept = {
    publicKeys,
    signature,
    sealed,
    copied: { iv, data },
  };
  const { kept, finished } = await store("readwrite");
  kept.put(keys.identity, "identity");
  kept.put(keys.receiving[0].pair, "receiving");
  kept.put(copy, "copy");
  kept.put(one, "rest");
  await finished;
  return {
    publicKeys: one.publicKeys,
    lost: await lost(),
    ...(await published()),
  };
}

async function refuses(key: CryptoKey, format: "pkcs8" | "jwk" | "raw") {
  try {
    await crypto.subtle.exportKey(format, key);
    return false;
  } catch {
    return true;
  }
}

async function use() {
  const gone = await lost();
  if (gone.length > 0) return { lost: gone };
  const { kept, finished } = await store("readonly");
  const [identity, receiving, copy, one] = (await Promise.all(
    [...NAMES, "rest"].map((name) => done(kept.get(name))),
  )) as [CryptoKeyPair, CryptoKeyPair, CryptoKey, Kept];
  await finished;
  const secret = [identity.privateKey, receiving.privateKey];
  const exportable = [];
  for (const key of secret) {
    for (const format of ["pkcs8", "jwk"] as const) {
      if (!(await refuses(key, format))) exportable.push(format);
    }
  }
  for (const format of ["raw", "jwk"] as const) {
    if (!(await refuses(copy, format))) exportable.push(format);
  }
  const opened = await open(
    suite2,
    receiving,
    new Uint8Array(one.sealed.enc),
    utf8("info"),
    new Uint8Array(one.sealed.ciphertext),
  );
  const signature = await crypto.subtle.sign(
    ECDSA,
    identity.privateKey,
    utf8(PLAIN),
  );
  const copied = await crypto.subtle.decrypt(
    { name: "AES-GCM", iv: one.copied.iv },
    copy,
    one.copied.data,
  );
  const verifies = (of: ArrayBuffer) =>
    crypto.subtle.verify(ECDSA, identity.publicKey, of, utf8(PLAIN));
  return {
    lost: gone,
    publicKeys: await Promise.all([identity, receiving].map(publicKey)),
    extractable: [...secret, copy].filter((key) => key.extractable).length,
    exportable,
    opened: new TextDecoder().decode(opened),
    signedBefore: await verifies(one.signature),
    signsStill: await verifies(signature),
    copied: new TextDecoder().decode(copied),
    plain: PLAIN,
  };
}

export type Page = { make: typeof make; use: typeof use };

Object.assign(globalThis, { device: { make, use } satisfies Page });
