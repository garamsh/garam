import { fromBase64, same } from "./bytes";
import { hashOf, readPoint, signed } from "./document";
import {
  readKeyDocument,
  repeated,
  SUITE_AES,
  SUITE_CHACHA,
  type KeyOwner,
} from "./key-document";
import { refuse } from "./refusal";
import {
  bytes,
  filled,
  int,
  list,
  obj,
  opt,
  str,
  type Of,
  type Shape,
} from "./shape";
import { isP256Point } from "./p256";

const approvalKey = obj({
  alg: str,
  credential: opt(filled),
  key: bytes,
  origin: opt(filled),
  rpId: opt(filled),
});

/** The shape of a device as an entry adds it. */
export const device = obj({
  approvalKey: opt(approvalKey),
  identityKey: bytes,
  keyDocument: signed,
  kind: str,
  name: str,
  role: str,
  suites: list(int),
}) as Shape<Device>;

/** The public part of the key a person unlocks to approve. */
export type ApprovalKey = Of<typeof approvalKey>;

/**
 * What the others know a device by. It is changed only by approving the
 * device anew.
 */
export type Device = {
  /** Left out only for a browser without a passkey. */
  approvalKey?: ApprovalKey;
  identityKey: string;
  keyDocument: Of<typeof signed>;
  /** `pc`, `phone` or `browser`. */
  kind: string;
  name: string;
  /** `host`, `viewer` or `both`. */
  role: string;
  suites: number[];
};

/** Whether a device of the role runs bots for the others. */
export function hosts(role: string): boolean {
  return role === "host" || role === "both";
}

/** A device's ID, the hash of its identity key. */
export function deviceId(identityKey: string): Promise<string> {
  return hashOf("device-id", fromBase64(identityKey));
}

// The characters nobody sees or that turn a text's direction. They are
// listed and not read from a Unicode table, which differs by release.
const unseen =
  /[\u0000-\u001f\u007f-\u009f\u00ad\u061c\u115f\u1160\u200b-\u200f\u2028-\u202e\u2060-\u206f\u3164\ufeff\uffa0]/;

/** Says whether a text may name a device. */
export function validName(name: string): boolean {
  const points = [...name].length;
  return (
    points >= 1 &&
    points <= 64 &&
    !unseen.test(name) &&
    !/\p{Surrogate}/u.test(name)
  );
}

/** Refuses with `device` one that breaks a rule of its kind. */
export async function checkDevice(d: Device, account: string): Promise<void> {
  if ((await readPoint(d.identityKey)) === null) refuse("device");
  if (
    !validName(d.name) ||
    d.suites.length < 1 ||
    d.suites.length > 8 ||
    repeated(d.suites) ||
    d.suites.includes(0)
  ) {
    refuse("device");
  }
  const key = d.approvalKey;
  switch (d.kind) {
    case "pc":
      if (!["host", "viewer", "both"].includes(d.role)) refuse("device");
      if (!(await signsEntries(key))) refuse("device");
      break;
    case "phone":
      if (d.role !== "viewer" || !(await signsEntries(key))) refuse("device");
      break;
    case "browser":
      if (d.role !== "viewer" || (key && !(await passkey(key)))) {
        refuse("device");
      }
      break;
    default:
      refuse("device");
  }
  if (
    hosts(d.role) &&
    !(d.suites.includes(SUITE_CHACHA) && d.suites.includes(SUITE_AES))
  ) {
    refuse("device");
  }
  const owner: KeyOwner = {
    id: await deviceId(d.identityKey),
    identityKey: d.identityKey,
    suites: d.suites,
  };
  try {
    await readKeyDocument(d.keyDocument, account, owner);
  } catch {
    refuse("device");
  }
}

/** Whether a key is one that may sign the list. */
async function signsEntries(key: ApprovalKey | undefined): Promise<boolean> {
  return (
    key !== undefined &&
    key.alg === "p256" &&
    key.credential === undefined &&
    key.origin === undefined &&
    key.rpId === undefined &&
    (await readPoint(key.key)) !== null
  );
}

async function passkey(key: ApprovalKey): Promise<boolean> {
  if (key.credential === undefined || !key.origin || !key.rpId) return false;
  const credential = fromBase64(key.credential);
  if (credential.length < 1 || credential.length > 1023) return false;
  const algorithm =
    key.alg === "webauthn-es256"
      ? { name: "ECDSA", namedCurve: "P-256" }
      : key.alg === "webauthn-rs256"
        ? { name: "RSASSA-PKCS1-v1_5", hash: "SHA-256" }
        : null;
  if (algorithm === null) return false;
  try {
    const given = fromBase64(key.key);
    const public_ = await crypto.subtle.importKey(
      "spki",
      given,
      algorithm,
      true,
      ["verify"],
    );
    // Two writings of one key would be two documents.
    const again = await crypto.subtle.exportKey("spki", public_);
    if (!same(new Uint8Array(again), given)) return false;
    // The point is the last 65 of the 91 bytes of such a key.
    if (key.alg === "webauthn-es256") {
      return given.length === 91 && isP256Point(given.subarray(26));
    }
    const rsa = public_.algorithm as RsaHashedKeyAlgorithm;
    return (
      rsa.modulusLength >= 2048 &&
      rsa.modulusLength <= 4096 &&
      same(rsa.publicExponent, new Uint8Array([1, 0, 1]))
    );
  } catch {
    return false;
  }
}
