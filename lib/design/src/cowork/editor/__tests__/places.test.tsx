import { describe, expect, it } from "vitest";

import { block, plain } from "../blocks";
import { fromMarkdown, layOut } from "../markdown";
import { carry, drawnOf, stretchOf } from "../places";

const title = (id: string) => `Title of ${id}`;
const laid = (md: string) => {
  const blocks = fromMarkdown(md, "me");
  return { ...layOut(blocks, title), blocks };
};
// What is sent for words chosen as they are drawn, from the first
// `from` to the end of the first `to` after it.
function chosen(md: string, from: string, to = from) {
  const { lines, markdown, blocks } = laid(md);
  expect(markdown).toBe(md);
  const texts = blocks.map((b) => plain(b.text));
  const i = texts.findIndex((x) => x.includes(from));
  const j = texts.findIndex((x, n) => n >= i && x.includes(to));
  const start = texts[i].indexOf(from);
  const at = stretchOf(
    lines,
    { block: blocks[i].id, at: start },
    {
      block: blocks[j].id,
      at: texts[j].indexOf(to, i === j ? start : 0) + to.length,
    },
  );
  return at && { quote: md.slice(at.start, at.end), at: at.start };
}

describe("words chosen in a page, as its Markdown holds them", () => {
  it.each([
    ["plain words", "# T\none two three", "two", "two"],
    ["words before which emoji stand", "🙂 가 two", "two", "two"],
    ["an emoji", "a 👩‍👩‍👧 b", "👩‍👩‍👧", "👩‍👩‍👧"],
    ["the inside of a mark", "a **bold one** b", "bold one", "bold one"],
    ["part of a mark", "a **bold one** b", "bold", "bold"],
    [
      "words around a mark",
      "a **bold** and _it_ b",
      "a bold and it b",
      "a **bold** and _it_ b",
    ],
    ["code", "run `make ci` now", "run make", "run `make"],
    [
      "the words of a link",
      "see [the site](https://a.b/(c)) now",
      "site",
      "site",
    ],
    [
      "words around a link",
      "see [the site](https://a.b) now",
      "see the site now",
      "see [the site](https://a.b) now",
    ],
    [
      "a page's chip, whole",
      "in [My plan](node:p-1) now",
      "plan",
      "[My plan](node:p-1)",
    ],
    [
      "a person's chip among words",
      "ask [@Minji](person:grn:a:b/c) now",
      "@Minji now",
      "[@Minji](person:grn:a:b/c) now",
    ],
    ["a line of a list", "x\n- [x] do **it** now", "do it", "do **it"],
    ["a line with returns", "a\r\nb c\r\nd", "c", "c"],
    ["a word after a break with a return", "a  \r\nb c", "c", "c"],
    ["words over a line break", "- one  \ntwo three", "onetwo", "one  \ntwo"],
    [
      "what looks like markup",
      "a <b> &amp; \\*c\\* d",
      "<b> &amp; \\*c",
      "<b> &amp; \\*c",
    ],
  ])("sends %s", (_, md, words, quote) => {
    const got = chosen(md, words);
    expect(got?.quote).toBe(quote);
    expect(md.startsWith(quote, got!.at)).toBe(true);
  });

  it("keeps a break out of words that end or begin beside it", () => {
    expect(chosen("one  \ntwo", "one")).toEqual({ quote: "one", at: 0 });
    expect(chosen("one  \ntwo", "two")).toEqual({ quote: "two", at: 6 });
    expect(chosen("a  \nb c d", " c")).toEqual({ quote: " c", at: 5 });
  });

  it("sends words over several lines with what makes each its kind", () => {
    expect(chosen("a b\n- c d\n> e f", "b", "e")?.quote).toBe("b\n- c d\n> e");
  });

  it("leaves out a line the words only reach the start of", () => {
    const { lines, blocks, markdown } = laid("one\n\ntwo");
    const at = stretchOf(
      lines,
      { block: blocks[0].id, at: 0 },
      { block: blocks[2].id, at: 0 },
    );
    expect(markdown.slice(at!.start, at!.end)).toBe("one");
  });

  it("finds words typed here whose marks are not drawn yet", () => {
    const b = block("bullet", "me", "say **it** <b>now</b>");
    const { lines, markdown } = layOut([b], title);
    expect(markdown).toBe("- say **it** **now**");
    const at = stretchOf(
      lines,
      { block: b.id, at: 4 },
      { block: b.id, at: 10 },
    );
    expect(markdown.slice(at!.start, at!.end)).toBe("**it**");
  });

  it("finds the words of a line the browser keeps spaces apart in", () => {
    const blocks = [
      block("p", "me", "one&nbsp; two <b>three</b>&nbsp;"),
      block("p", "me", "next"),
    ];
    const { lines, markdown } = layOut(blocks, title);
    const [one, next] = blocks.map((b) => b.id);
    const quote = (from: [string, number], to: [string, number]) => {
      const at = stretchOf(
        lines,
        { block: from[0], at: from[1] },
        { block: to[0], at: to[1] },
      );
      return at && markdown.slice(at.start, at.end);
    };
    expect(quote([one, 5], [one, 8])).toBe("two");
    expect(quote([one, 5], [next, 4])).toBe("two **three** \nnext");
  });

  it.each([
    ["say more <br>next one", "say more  \nnext one"],
    ["say more&nbsp;<br>next one", "say more  \nnext one"],
  ])(
    "finds the words of a line with a space before its break: %s",
    (html, md) => {
      const b = block("p", "me", html);
      const { lines, markdown } = layOut([b], title);
      expect(markdown).toBe(md);
      const quote = (from: number, to: number) => {
        const at = stretchOf(
          lines,
          { block: b.id, at: from },
          { block: b.id, at: to },
        );
        return at && markdown.slice(at.start, at.end);
      };
      expect(quote(4, 8)).toBe("more");
      expect(quote(4, 9)).toBe("more ");
      expect(quote(4, 13)).toBe(md.slice(4, -4));
      expect(quote(9, 13)).toBe("next");
      // The space alone is one of those before the break.
      expect(quote(8, 13)?.trim()).toBe("next");
    },
  );

  it("answers nothing for words of which some are not found, and never the rest", () => {
    // The star that is drawn could be one of the marks'.
    const blocks = [
      block("p", "me", "<b>a</b>*_a_"),
      block("p", "me", "next"),
      block("p", "me", "<b>c</b>*_c_"),
    ];
    const { lines } = layOut(blocks, title);
    const [first, next, last] = blocks.map((b) => b.id);
    const from = (block: string, at: number, to: string, until: number) =>
      stretchOf(lines, { block, at }, { block: to, at: until });
    expect(from(first, 0, next, 4)).toBeUndefined();
    expect(from(next, 0, last, 1)).toBeUndefined();
    expect(from(next, 0, last, 0)).toBeDefined();
    // Past the end of what is known of a line.
    expect(from(next, 0, next, 9)).toBeUndefined();
    expect(from(next, 9, last, 0)).toBeUndefined();
  });

  it("answers nothing for no words", () => {
    const { lines, blocks } = laid("one");
    const spot = { block: blocks[0].id, at: 1 };
    expect(stretchOf(lines, spot, spot)).toBeUndefined();
    expect(stretchOf(lines, spot, { block: "none", at: 2 })).toBeUndefined();
  });

  it("draws the words again where they were chosen", () => {
    const MARKS = [
      "**",
      "_",
      "~~",
      "`",
      "[x](https://a.b)",
      "[@m](person:p:q)",
      "  \n",
      "\n- ",
      "\n",
      " ",
      "가",
      "🙂",
      "a",
      "b",
    ];
    let seed = 7;
    const next = (n: number) =>
      (seed = (seed * 1103515245 + 12345) % 2147483648) % n;
    let compared = 0;
    for (let round = 0; round < 1500; round++) {
      const md = Array.from(
        { length: 12 },
        () => MARKS[next(MARKS.length)],
      ).join("");
      const { lines, blocks } = laid(md);
      const i = next(blocks.length);
      const text = plain(blocks[i].text);
      if (text.length < 2) continue;
      const from = next(text.length - 1);
      const to = from + 1 + next(text.length - from);
      const at = stretchOf(
        lines,
        { block: blocks[i].id, at: from },
        { block: blocks[i].id, at: to },
      );
      const again = drawnOf(lines, at!);
      expect(again, md).toHaveLength(1);
      // A chip is drawn whole, so it may reach past what was chosen.
      expect(again[0].from, md).toBeLessThanOrEqual(from);
      expect(again[0].to, md).toBeGreaterThanOrEqual(to);
      if (!md.includes("person")) {
        expect([again[0].from, again[0].to], md).toEqual([from, to]);
        compared++;
      }
    }
    expect(compared).toBeGreaterThan(200);
  });
});

describe("a place in a body that is written on", () => {
  const now = (was: string, next: string, quote: string) => {
    const start = was.indexOf(quote);
    const at = carry(was, next)({ start, end: start + quote.length });
    return at && next.slice(at.start, at.end);
  };
  it.each([
    ["before them", "one two", "zero one two", "two", "two"],
    ["after them", "one two", "one two three", "one", "one"],
    ["inside them", "one two", "one big two", "one two", "one big two"],
    ["at their start", "a two", "a xtwo", "two", "two"],
    ["at their end", "two b", "twox b", "two", "two"],
    ["over their end", "one two, six", "one six", "one two", "one "],
  ])(
    "keeps to its words when something is typed %s",
    (_, was, next, quote, left) => {
      expect(now(was, next, quote)).toBe(left);
    },
  );
  it("is gone with its words", () => {
    expect(now("one two three", "one  three", "two")).toBeUndefined();
    expect(now("a two b", "a   b", "two")).toBeUndefined();
  });
});
