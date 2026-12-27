import { describe, expect, it } from "vitest";

import { toBase64 } from "./bytes";
import { encode, sign } from "./document";
import { generateDeviceKeys } from "./keys";
import { bytes, filled, hash, int, list, obj, str } from "./shape";
import { reasonOf } from "./testing";

// The vectors reach a shape through the byte comparison as well, so the
// shapes and the writer are held to what they refuse here.
describe("a member of another type", () => {
  it.each([
    ["str number", () => str(1)],
    ["str lone surrogate", () => str("\ud800")],
    ["filled empty", () => filled("")],
    ["int text", () => int("1")],
    ["int fraction", () => int(1.5)],
    ["int negative", () => int(-1)],
    ["bytes padded", () => bytes("AA==")],
    ["hash of 31 bytes", () => hash(toBase64(new Uint8Array(31)))],
    ["list not an array", () => list(str)({})],
    ["obj null", () => obj({})(null)],
    ["obj array", () => obj({})([])],
    ["obj another member", () => obj({ a: str })({ a: "", b: "" })],
    ["obj missing member", () => obj({ a: str })({})],
  ])("%s is refused", async (_, read) => {
    expect(await reasonOf(read)).toBe("form");
  });

  it("is read where it is of the type", () => {
    const shape = obj({ a: list(int), b: hash });
    const value = { a: [0, 1], b: toBase64(new Uint8Array(32)) };
    expect(shape(value)).toEqual(value);
  });
});

describe("a value no document holds", () => {
  it.each([
    ["null", null],
    ["a fraction", 1.5],
    ["a negative integer", -1],
    ["a lone surrogate", "\ud800"],
    ["a function", () => 1],
    ["an undefined in a list", [undefined]],
  ])("%s is not written", async (_, value) => {
    expect(await reasonOf(() => encode(value))).toBe("form");
  });

  it("is not signed past the size of a document", async () => {
    const { identity } = await generateDeviceKeys(0);
    const signing = (length: number) => () =>
      sign("leaving", "a".repeat(length), identity.privateKey);
    expect(await reasonOf(signing(16382))).toBe("");
    expect(await reasonOf(signing(16383))).toBe("size");
  });
});
