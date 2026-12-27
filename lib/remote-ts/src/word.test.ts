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
    expect(named(taken[0].word!)).toEqual(named(JSON.parse(c.word) as Word));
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

describe("a written word", () => {
  it("is read back", () => {
    const word = newWord("chat.read", { chat: "c1", place: 2 });
    const read = readWord(writeWord(word), "live", browser, pc);
    expect(read.word).toEqual(JSON.parse(JSON.stringify(word)));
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
