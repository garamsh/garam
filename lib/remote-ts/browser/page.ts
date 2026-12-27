// What browser/keys.mjs runs in a page: it makes a device's keys and
// keeps them in IndexedDB, and in a later run of the browser uses what
// it reads back.
import { utf8 } from "../src/bytes";
import { aes256gcm, open, seal } from "../src/hpke";
import { generateDeviceKeys, publicKey } from "../src/keys";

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
    aes256gcm,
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
  return { publicKeys: one.publicKeys, lost: await lost() };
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
    aes256gcm,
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
