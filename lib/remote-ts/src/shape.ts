import { fromBase64 } from "./bytes";
import { refuse } from "./refusal";

/** Checks a parsed value and answers it, or refuses with `form`. */
export type Shape<T> = (value: unknown) => T;

/** The type a shape reads. */
export type Of<S> = S extends Shape<infer T> ? T : never;

/**
 * The members of the JSON object a text holds, or refuses with `form`.
 */
export function members(text: string): Record<string, unknown> {
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    refuse("form");
  }
  return typeof value === "object" && value !== null
    ? (value as Record<string, unknown>)
    : refuse("form");
}

/** Says whether a string holds no half of a pair. */
export function wellFormed(text: string): boolean {
  return !/\p{Surrogate}/u.test(text);
}

/** A string of well-formed Unicode. */
export const str: Shape<string> = (v) =>
  typeof v === "string" && wellFormed(v) ? v : refuse("form");

/** A text that is left out where it is empty. */
export const filled: Shape<string> = (v) => str(v) || refuse("form");

/** An integer a document can hold. */
export const int: Shape<number> = (v) =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0
    ? v
    : refuse("form");

/** Bytes as canonical base64url. */
export const bytes: Shape<string> = (v) => {
  fromBase64(str(v));
  return v as string;
};

/** Bytes that are left out where there are none. */
export const filledBytes: Shape<string> = (v) => bytes(v) || refuse("form");

/** 32 bytes: a hash, a device's ID or a random value. */
export const hash: Shape<string> = (v) =>
  fromBase64(str(v)).length === 32 ? (v as string) : refuse("form");

/** Any value, for a member whose shape another member decides. */
export const any: Shape<unknown> = (v) => v;

/** A list of one shape. */
export function list<T>(one: Shape<T>): Shape<T[]> {
  return (v) => (Array.isArray(v) ? v.map(one) : refuse("form"));
}

type Member<T> = Shape<T> & { optional?: true };

/** A member an object may leave out. */
export function opt<T>(shape: Shape<T>): Member<T> & { optional: true } {
  return Object.assign((v: unknown) => shape(v), { optional: true as const });
}

type Members = Record<string, Member<unknown>>;

type Read<M extends Members> = {
  [K in keyof M as M[K] extends { optional: true } ? never : K]: Of<M[K]>;
} & {
  [K in keyof M as M[K] extends { optional: true } ? K : never]?: Of<M[K]>;
};

/** An object with these members and no other. */
export function obj<M extends Members>(members: M): Shape<Read<M>> {
  return (v) => {
    if (typeof v !== "object" || v === null || Array.isArray(v)) {
      return refuse("form");
    }
    const given = v as Record<string, unknown>;
    for (const name of Object.keys(given)) {
      if (!Object.hasOwn(members, name)) refuse("form");
    }
    for (const [name, member] of Object.entries(members)) {
      if (Object.hasOwn(given, name)) member(given[name]);
      else if (!member.optional) refuse("form");
    }
    return given as Read<M>;
  };
}
