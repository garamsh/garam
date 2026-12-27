import { describe, expect, it } from "vitest";

import { fromBase64, toBase64, utf8 } from "./bytes";
import { validName } from "./device";
import {
  decode,
  encode,
  hashOf,
  input,
  readSigned,
  type Purpose,
} from "./document";
import { readEnvelope, readHead } from "./envelope";
import { any } from "./shape";
import { reasonOf, vectors } from "./testing";

type Vectors = {
  encode: {
    name: string;
    json: string;
    document?: string;
    refused?: string;
  }[];
  names: { name: string; valid: boolean }[];
  purposes: {
    purpose: Purpose;
    data: string;
    input: string;
    hash: string;
  }[];
  outer: {
    signed: { name: string; json: string; read: unknown }[];
    envelopes: { name: string; json: string; read: unknown }[];
  };
};

const file = vectors<Vectors>("documents.json");

describe("documents.json", () => {
  it.each(file.encode.filter((c) => !c.refused))("$name", (c) => {
    expect(toBase64(encode(JSON.parse(c.json)))).toBe(c.document);
  });

  // JSON.parse reads 1.0 and 1e3 as integers, so what is not one is
  // refused as a document is read: by its bytes.
  it.each(file.encode.filter((c) => c.refused))("$name", async (c) => {
    const read = () => decode(utf8(c.json), any);
    expect(await reasonOf(read)).toBe(c.refused);
  });

  it.each(file.names)("name $name", (c) => {
    expect(validName(c.name)).toBe(c.valid);
  });

  it.each(file.purposes)("purpose $purpose", async (c) => {
    const data = fromBase64(c.data);
    expect(toBase64(input(c.purpose, data))).toBe(c.input);
    expect(await hashOf(c.purpose, data)).toBe(c.hash);
  });

  it.each(file.outer.signed)("outer $name", (c) => {
    expect(readSigned(c.json)).toEqual(c.read);
  });

  it.each(file.outer.envelopes)("outer envelope $name", (c) => {
    expect(readEnvelope(c.json)).toEqual(c.read);
  });
});

describe("base64url", () => {
  it.each(["AA==", "A", "AB", "AAB", "A+A", "AA\n"])(
    "refuses %j",
    async (t) => {
      expect(await reasonOf(() => fromBase64(t))).toBe("form");
    },
  );
});

describe("what is no object", () => {
  it.each(["", "{", "null", "1", '"a"'])(
    "is refused as a signed document and as an envelope: %j",
    async (text) => {
      expect(await reasonOf(() => readSigned(text))).toBe("form");
      expect(await reasonOf(() => readEnvelope(text))).toBe("form");
    },
  );
});

it("refuses a document that nests deeper than the stack takes", async () => {
  const deep = utf8("[".repeat(8_000) + "]".repeat(8_000));
  expect(await reasonOf(() => decode(deep, any))).toBe("form");
});

it("refuses a head with an empty enc", async () => {
  const hash = toBase64(new Uint8Array(32));
  const head = {
    account: "a",
    at: 1,
    ciphertextHash: hash,
    class: "live",
    enc: "AAAA",
    from: hash,
    key: 1,
    list: hash,
    number: 1,
    suite: 2,
    to: hash,
    until: 2,
    v: 1,
  };
  const read = (enc: string) => () =>
    readHead(toBase64(encode({ ...head, enc })));
  expect(await reasonOf(read("AAAA"))).toBe("");
  expect(await reasonOf(read(""))).toBe("form");
});
