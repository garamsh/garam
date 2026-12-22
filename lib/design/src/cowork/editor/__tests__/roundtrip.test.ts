import { describe, expect, it } from "vitest";

import type { Block } from "../../port/model";
import { block } from "../blocks";
import { fromMarkdown, rereadMarkdown, toMarkdown } from "../markdown";

const title = (id: string) => `Title of ${id}`;
const there = (md: string) => toMarkdown(fromMarkdown(md, "me"), title);

const BODY = [
  "# Plan",
  "",
  "<!-- bot loa: sum up -->",
  "List<String> & Map<K, V> &amp; &lt;b&gt;",
  "foo  ",
  "bar",
  "7. seven",
  "7. seven again",
  "* star",
  "  - nested",
  "- [X] big X",
  "```ts",
  "const a = `x` ** 2;",
  "```",
  "| a | b |",
  "| --- | --- |",
  "[Old title](node:p-1)",
  "[a](node:p-1) and [b](node:p-2)",
  "see [@Minji](person:grn:garam:iam::user/abc) in [Plan](node:p-1).",
  "[x](https://a.b/_c_d_(e)?q=1&r=2)",
  "<!-- something else -->",
  "<details><summary>x</summary></details>",
  "\\*not a mark\\* __strong__ snake_case_name",
  "****",
  "-----",
  "tab\tand\u00a0nbsp   ",
].join("\n");

// A small generator with a seed, so a failure is the same every run.
const random = (seed: number) => () => {
  seed = (seed * 1103515245 + 12345) % 2147483648;
  return seed / 2147483648;
};
const PIECES = [
  ..."ab한글 \n\n\t*_~`[]()<>&#-+.!|\\\"'0123456789:/",
  "**",
  "~~",
  "  \n",
  "\r\n",
  "\n- ",
  "\n1. ",
  "\n> ",
  "\n# ",
  "\n- [ ] ",
  "\n---\n",
  "\n```\n",
  "](node:p)",
  "[x](https://a.b)",
  "[@m](person:p:q)",
  "<br>",
  "&lt;",
  "&nbsp;",
  "\u00a0",
  "\n<!-- bot a: b -->\n",
  "<!-- x -->",
];
const bodyOf = (seed: number) => {
  const next = random(seed);
  return Array.from(
    { length: 1 + Math.floor(next() * 40) },
    () => PIECES[Math.floor(next() * PIECES.length)],
  ).join("");
};

describe("a body read and written back", () => {
  it("is the same text, whatever it holds", () => {
    expect(there(BODY)).toBe(BODY);
    expect(there("")).toBe("");
    expect(there("a\r\nb\r\n")).toBe("a\r\nb\r\n");
  });

  it("is the same text for bodies nobody thought of", () => {
    for (let seed = 1; seed <= 3000; seed++) {
      const md = bodyOf(seed);
      expect(there(md), JSON.stringify(md)).toBe(md);
    }
  });

  it("changes only the line that was changed", () => {
    const blocks = fromMarkdown(BODY, "me");
    const at = blocks.findIndex((b) => b.type === "h1");
    blocks[at] = { ...blocks[at], text: "Plans" };
    expect(toMarkdown(blocks, title)).toBe(BODY.replace("# Plan", "# Plans"));
  });

  it("numbers a moved line by its new place", () => {
    const [a, b, c] = fromMarkdown("1. a\n2. b\n3. c", "me");
    expect(toMarkdown([c, a, b], title)).toBe("1. c\n2. a\n3. b");
  });
});

describe("the words of a line", () => {
  const write = (text: string) => toMarkdown([block("p", "me", text)], title);

  it("keeps words that look like a tag", () => {
    expect(write("List&lt;String&gt; &amp;amp; x")).toBe(
      "List<String> &amp; x",
    );
  });

  it("keeps a line break", () => {
    expect(write("foo<br>bar")).toBe("foo  \nbar");
    expect(write("foo\nbar")).toBe("foo  \nbar");
    // What a browser leaves at the end of a line is not a break.
    expect(write("foo<br>")).toBe("foo");
    const [line, ...rest] = fromMarkdown("foo  \nbar", "me");
    expect(line.text).toBe("foo<br>bar");
    expect(rest).toEqual([]);
  });

  it("keeps an address with brackets and underscores whole", () => {
    const [line] = fromMarkdown("[x](https://a.b/_c_(d))", "me");
    expect(line.text).toBe('<a href="https://a.b/_c_(d)">x</a>');
    expect(write(`${line.text}!`)).toBe("[x](https://a.b/_c_(d))!");
  });

  it("reads two page links in a line as two", () => {
    const [line] = fromMarkdown("[a](node:p-1) and [b](node:p-2)", "me");
    expect(line.type).toBe("p");
    expect(write(`${line.text}.`)).toBe("[a](node:p-1) and [b](node:p-2).");
  });
});

describe("a body changed as Markdown", () => {
  const drawing: Block = {
    id: "c",
    type: "canvas",
    text: "",
    by: "me",
    strokes: ["M0 0 L1 1"],
  };
  const table: Block = {
    id: "t",
    type: "table",
    text: "",
    by: "me",
    rows: [["a"], ["1"]],
  };
  const held = [
    ...fromMarkdown("one\n<!-- bot loa: x -->\ntwo\nthree", "minji"),
    drawing,
    table,
  ];
  const md = toMarkdown(held, title);

  it("leaves every line as it is where nothing was changed", () => {
    expect(rereadMarkdown(md, held, title, "me")).toEqual(held);
  });

  it("changes the one line, under its own ID, and keeps the rest", () => {
    const next = rereadMarkdown(
      md.replace("two", "two more"),
      held,
      title,
      "me",
    );
    expect(next.map((b) => b.id)).toEqual(held.map((b) => b.id));
    expect(next[2]).toMatchObject({ text: "two more", by: "me" });
    expect(next.filter((_, i) => i !== 2)).toEqual(
      held.filter((_, i) => i !== 2),
    );
  });

  it("does not give a new line the ID of the one it came before", () => {
    const next = rereadMarkdown(
      md.replace("two", "unrelated\ntwo more"),
      held,
      title,
      "me",
    );
    expect(next.find((b) => b.id === held[2].id)?.text).toBe("two more");
    expect(held.map((b) => b.id)).not.toContain(next[2].id);
  });

  it("drops the line that was taken out alone", () => {
    const next = rereadMarkdown(md.replace("two\n", ""), held, title, "me");
    expect(next).toEqual(held.filter((_, i) => i !== 2));
  });
});
