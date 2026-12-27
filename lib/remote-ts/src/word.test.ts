import { describe, expect, it } from "vitest";

import { utf8 } from "./bytes";
import type { Device } from "./device";
import { parseStrict } from "./json";
import { reasonOf, vectors } from "./testing";
import { MAX_WORD, newWord, readWord, writeWord, type Word } from "./word";

const device = (kind: string, role: string) => ({ kind, role }) as Device;
const browser = device("browser", "viewer");
const pc = device("pc", "both");
const laptop = device("pc", "host");

const file =
  vectors<{ name: string; word: string; refused?: string }[]>("words.json");

describe("words.json", () => {
  it.each(file)("$name", (c) => {
    // Every pair and class that could say a word at all.
    const read = [
      [browser, pc],
      [pc, browser],
      [pc, laptop],
    ].flatMap(([from, to]) =>
      ["kept", "live", "latest"].map((kind) =>
        readWord(utf8(c.word), kind, from, to),
      ),
    );
    const taken = read.filter((r) => r.word);
    if (c.refused) {
      expect(taken).toEqual([]);
      expect(read.map((r) => r.refused)).toContain(c.refused);
      if (c.refused !== "word") {
        expect(new Set(read.map((r) => r.refused))).toEqual(
          new Set([c.refused]),
        );
      }
      return;
    }
    expect(taken.length).toBeGreaterThan(0);
    // The members the table names: one nobody knows may nest deeper
    // than a comparison of the whole can go.
    const named = (w: Word) =>
      [w.word, w.id, w.answers, w.received, w.oldest, w.data] as const;
    const said = JSON.parse(c.word) as Word;
    // The one name a reader drops (spec 10.4).
    if (c.name.startsWith("a space of a kind nobody knows")) {
      delete (said.data as { recipientSpace: { name?: string } }).recipientSpace
        .name;
    }
    expect(named(taken[0].word!)).toEqual(named(said));
  });
});

describe("a word's JSON", () => {
  it.each([
    ["cut", utf8('{"a":1')],
    ["no UTF-8", new Uint8Array([0x22, 0xff, 0x22])],
    ["after a byte order mark", utf8("\ufeff{}")],
  ])("that is %s is refused", async (_, body) => {
    expect(await reasonOf(() => parseStrict(body))).toBe("word");
  });

  it("nests 10,000 levels and no more", async () => {
    const nested = (n: number) => utf8("[".repeat(n) + "]".repeat(n));
    expect(await reasonOf(() => parseStrict(nested(10_000)))).toBe("");
    expect(await reasonOf(() => parseStrict(nested(10_001)))).toBe("word");
  });
});

describe("a number written otherwise", () => {
  it.each(["1.0", "1e0", "10E-1", "-1.0"])(
    "is no integer where one is named: %s",
    (number) => {
      const body = `{"word":"ack","id":"${newWord("ack").id}",`;
      const read = (received: string) =>
        readWord(utf8(`${body}"received":${received}}`), "live", pc, laptop);
      expect(read(number).refused).toBe("word");
    },
  );

  it("is passed over where nobody names the member", () => {
    const text = '{"a":1.5,"b":[1e3,"1.0"],"c":-0}';
    expect(parseStrict(utf8(text))).toEqual({ a: 0.5, b: [0.5, "1.0"], c: -0 });
  });
});

it("keeps no name of a space whose kind it does not know", () => {
  const sent = file.find((c) => c.word.startsWith('{"word":"view",'))!;
  const word = JSON.parse(sent.word) as {
    data: { bots: { space: object }[] };
  };
  word.data.bots[0].space = { kind: "team", name: "Acme" };
  const read = readWord(utf8(JSON.stringify(word)), "live", pc, browser);
  const data = read.word?.data as typeof word.data;
  expect(data.bots[0].space).toEqual({ kind: "team" });
});

describe("a written word", () => {
  it("is read back", () => {
    const word = newWord("chat.read", { chat: "c1", place: 2 });
    const read = readWord(writeWord(word), "live", browser, pc);
    expect(read.word).toEqual(JSON.parse(JSON.stringify(word)));
  });

  it("is not written with half a character", async () => {
    const text = { bot: "b1", text: "a\ud800", writtenAt: 1 };
    const write = () => writeWord(newWord("chat.write", text));
    expect(await reasonOf(write)).toBe("word");
  });

  it("is not written past the size of a word", async () => {
    const word = newWord("ack");
    const rest = MAX_WORD - writeWord({ ...word, word: "" }).length;
    const sized = (n: number) => () =>
      writeWord({ ...word, word: "a".repeat(n) });
    expect(await reasonOf(sized(rest))).toBe("");
    expect(await reasonOf(sized(rest + 1))).toBe("size");
  });
});
