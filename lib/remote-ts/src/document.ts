import { concat, fromBase64, same, toBase64, utf8, type Bytes } from "./bytes";
import { refuse } from "./refusal";
import { bytes, members, obj, wellFormed, type Shape } from "./shape";
import { isP256Point } from "./p256";

/** The version of the format, the member v of a document. */
export const VERSION = 1;

/** The most bytes of a document. */
export const MAX_DOCUMENT = 16384;

/** What a signature or a hash is for (spec 3.3). */
export type Purpose =
  | "device-id"
  | "list-entry"
  | "key-document"
  | "approval-offer"
  | "approval-commit"
  | "approval-qr"
  | "approval-numbers"
  | "envelope"
  | "seal"
  | "send-approval"
  | "leaving"
  | "session";

/** A document and its signature, both base64url as they travel. */
export type Signed = { document: string; signature: string };

/** The shape of a signed document. */
export const signed: Shape<Signed> = obj({
  document: bytes,
  signature: bytes,
});

/**
 * Reads the object a signed document travels as. Its form is free: a
 * member that is not known is passed over.
 */
export function readSigned(text: string): Signed {
  const { document, signature } = members(text);
  return signed({ document, signature });
}

/**
 * Writes the one form of a document: RFC 8785 with integers alone. A
 * member whose value is undefined is left out.
 */
export function encode(value: unknown): Bytes {
  return utf8(write(value));
}

// JSON.stringify escapes a well-formed string exactly as spec 3.1 does.
function write(value: unknown): string {
  switch (typeof value) {
    case "boolean":
      return String(value);
    case "string":
      return wellFormed(value) ? JSON.stringify(value) : refuse("form");
    case "number":
      return Number.isSafeInteger(value) && value >= 0
        ? String(value)
        : refuse("form");
    case "object": {
      if (value === null) return refuse("form");
      if (Array.isArray(value)) return `[${value.map(write).join(",")}]`;
      const given = value as Record<string, unknown>;
      const members = Object.keys(given)
        .filter((name) => given[name] !== undefined)
        .sort()
        .map((name) => `${write(name)}:${write(given[name])}`);
      return `{${members.join(",")}}`;
    }
    default:
      return refuse("form");
  }
}

/**
 * Reads a document. Writing what was parsed again has to give the same
 * bytes, which refuses white space, another order, a repeated member
 * and every other writing.
 */
export function decode<T>(document: Uint8Array, shape: Shape<T>): T {
  if (document.length > MAX_DOCUMENT) refuse("size");
  let value: unknown;
  try {
    const text = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });
    value = JSON.parse(text.decode(document));
  } catch {
    refuse("form");
  }
  const v = (value as { v?: unknown } | null)?.v;
  if (typeof v === "number" && Number.isSafeInteger(v) && v >= 0) {
    if (v !== VERSION) refuse("version");
  }
  let written: Bytes;
  try {
    written = encode(value);
  } catch {
    // Also what nests deeper than the stack takes.
    return refuse("form");
  }
  if (!same(written, document)) refuse("form");
  return shape(value);
}

/** The bytes that are signed or hashed for a purpose. */
export function input(purpose: Purpose, ...data: Uint8Array[]): Bytes {
  return concat(utf8(`remote-devices/v1/${purpose}\0`), ...data);
}

/** SHA-256 of the input of a purpose, as the documents write a hash. */
export async function hashOf(
  purpose: Purpose,
  ...data: Uint8Array[]
): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", input(purpose, ...data));
  return toBase64(new Uint8Array(digest));
}

/** Signs a document for a purpose with a P-256 key. */
export async function sign(
  purpose: Purpose,
  document: unknown,
  key: CryptoKey,
): Promise<Signed> {
  const written = encode(document);
  if (written.length > MAX_DOCUMENT) refuse("size");
  const signature = await crypto.subtle.sign(
    { name: "ECDSA", hash: "SHA-256" },
    key,
    input(purpose, written),
  );
  return {
    document: toBase64(written),
    signature: toBase64(new Uint8Array(signature)),
  };
}

/**
 * Reads a P-256 public key of 65 bytes, or answers null where that is
 * no point of the curve.
 */
export async function readPoint(key: string): Promise<CryptoKey | null> {
  try {
    const point = fromBase64(key);
    if (!isP256Point(point)) return null;
    return await crypto.subtle.importKey(
      "raw",
      point,
      { name: "ECDSA", namedCurve: "P-256" },
      false,
      ["verify"],
    );
  } catch {
    return null;
  }
}

/** Refuses with `signature` what key did not sign for the purpose. */
export async function verify(
  purpose: Purpose,
  given: Signed,
  key: string,
): Promise<void> {
  const public_ = await readPoint(key);
  const signature = fromBase64(given.signature);
  const holds =
    public_ !== null &&
    signature.length === 64 &&
    (await crypto.subtle.verify(
      { name: "ECDSA", hash: "SHA-256" },
      public_,
      signature,
      input(purpose, fromBase64(given.document)),
    ));
  if (!holds) refuse("signature");
}
