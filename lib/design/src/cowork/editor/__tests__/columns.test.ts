import { describe, expect, it } from "vitest";

import type { Block } from "../../port/model";
import { moveLines } from "../../blocks/move";
import {
  addColumns,
  beside,
  columnsOf,
  drawnLines,
  groupsOf,
  isMark,
  settle,
  strayMarks,
  toColumn,
} from "../columns";
import { fromMarkdown, rereadMarkdown, toMarkdown } from "../markdown";

const title = () => "";
const read = (body: string) => fromMarkdown(body, "me");
const body = (blocks: Block[]) => toMarkdown(blocks, title);
const lines = (...all: string[]) => all.join("\n");

const OPEN = "<!-- columns -->";
const NEXT = "<!-- column -->";
const END = "<!-- /columns -->";

const idOf = (blocks: Block[], markdown: string) =>
  blocks.find((b) => b.source?.markdown === markdown)!.id;
// Every line that is no mark, however they stand: a change of layout
// leaves each as it was.
const kept = (blocks: Block[]) =>
  blocks
    .filter((b) => !isMark(b.type))
    .map((b) => body([b]))
    .sort();
const columns = (blocks: Block[]) =>
  groupsOf(blocks).map((g) =>
    columnsOf(blocks, g).map((c) => c.map((b) => body([b]))),
  );

describe("the marks of a page's columns", () => {
  const TWO = lines(OPEN, "## a", "b", NEXT, "- [ ] c", END, "d");

  it("are read as marks and written back as they were", () => {
    const read1 = read(TWO);
    expect(read1.map((b) => b.type)).toEqual([
      "columns",
      "h2",
      "p",
      "column",
      "todo",
      "columnsEnd",
      "p",
    ]);
    expect(columns(read1)).toEqual([[["## a", "b"], ["- [ ] c"]]]);
    expect(body(read1)).toBe(TWO);
  });

  it("pass over spaces and a return at their end", () => {
    const CRLF = `${OPEN} \r\na\r\n${NEXT}\r\nb\r\n${END}  \r`;
    expect(columns(read(CRLF))).toHaveLength(1);
    expect(body(read(CRLF))).toBe(CRLF);
  });

  it("are never part of the line above", () => {
    const BROKEN = lines(OPEN, "a  ", NEXT, "b  ", END);
    expect(columns(read(BROKEN))).toEqual([[["a  "], ["b  "]]]);
    expect(body(read(BROKEN))).toBe(BROKEN);
  });

  it.each([
    ["an opening with no close", lines(OPEN, "a", NEXT, "b")],
    ["an opening before another", lines(OPEN, "a")],
    ["a close alone", lines("a", END)],
    ["a separator alone", lines("a", NEXT)],
    ["a group with no separator", lines(OPEN, "a", END)],
    ["a group of four", lines(OPEN, NEXT, "a", NEXT, NEXT, END)],
  ])("that are part of no group stay as lines: %s", (_, stray) => {
    const held = read(stray);
    expect(strayMarks(held).size).toBe(
      held.filter((b) => isMark(b.type)).length,
    );
    // Reading removes nothing, and they are drawn with their own text.
    expect(body(held)).toBe(stray);
    expect(body(drawnLines(held))).toBe(stray);
    expect(drawnLines(held).some((b) => isMark(b.type))).toBe(false);
  });

  it("that are part of no group go with the next change", () => {
    const held = drawnLines(read(lines("a", END, "b", OPEN, "c")));
    const changed = held.map((b) =>
      b.text === "c" ? { ...b, text: "c!" } : b,
    );
    expect(body(settle(held, changed))).toBe(lines("a", "b", "c!"));
  });

  it("stay where one is the line being written", () => {
    const held = drawnLines(read(lines("a", END, NEXT)));
    const changed = held.map((b, i) =>
      i === 1 ? { ...b, text: `${b.text} x` } : b,
    );
    expect(body(settle(held, changed))).toBe(lines("a", `${END} x`));
  });
});

describe("a change of layout", () => {
  const DOC = lines("a", "b", OPEN, "c", "d", NEXT, "e", END, "f");
  const at = (doc: Block[], name: string) => idOf(doc, name);

  it("makes a group around a line another is put beside", () => {
    const doc = read(lines("a", "b", "c"));
    const made = beside(doc, at(doc, "c"), at(doc, "a"), "right", "me")!;
    expect(body(made)).toBe(lines(OPEN, "a", NEXT, "c", END, "b"));
    const left = beside(doc, at(doc, "c"), at(doc, "a"), "left", "me")!;
    expect(body(left)).toBe(lines(OPEN, "c", NEXT, "a", END, "b"));
  });

  it("adds a third column, and no fourth", () => {
    const doc = read(DOC);
    const three = beside(doc, at(doc, "f"), at(doc, "e"), "left", "me")!;
    expect(columns(three)).toEqual([[["c", "d"], ["f"], ["e"]]]);
    expect(
      beside(three, at(three, "a"), at(doc, "e"), "right", "me"),
    ).toBeNull();
  });

  it("drops a column its last line leaves, and the group with one", () => {
    const doc = read(DOC);
    const out = moveLines(doc, [at(doc, "e")], at(doc, "f"), true)!;
    expect(body(settle(doc, out))).toBe(lines("a", "b", "c", "d", "f", "e"));
  });

  it("keeps a column that was empty before the change", () => {
    const doc = read(lines(OPEN, "a", NEXT, END, "b"));
    const changed = doc.map((x) => (x.text === "b" ? { ...x, text: "B" } : x));
    expect(body(settle(doc, changed))).toBe(lines(OPEN, "a", NEXT, END, "B"));
  });

  it("swaps two columns by putting one line past the other", () => {
    const doc = read(lines(OPEN, "a", NEXT, "b", END));
    const made = beside(doc, at(doc, "a"), at(doc, "b"), "right", "me")!;
    expect(body(made)).toBe(lines(OPEN, "b", NEXT, "a", END));
    expect(beside(doc, at(doc, "a"), at(doc, "b"), "left", "me")).toBeNull();
  });

  it("moves a line to the column beside its own", () => {
    const doc = read(DOC);
    const right = toColumn(doc, at(doc, "c"), 1)!;
    expect(columns(right)).toEqual([[["d"], ["e", "c"]]]);
    expect(toColumn(doc, at(doc, "c"), -1)).toBeNull();
    expect(toColumn(doc, at(doc, "a"), 1)).toBeNull();
  });

  it("takes two spaces off the line a mark is put under", () => {
    const doc = read(lines("a  ", "- b"));
    const made = beside(doc, at(doc, "- b"), at(doc, "a  "), "right", "me")!;
    expect(body(made)).toBe(lines(OPEN, "a", NEXT, "- b", END));
  });

  it("makes empty columns where a line stands", () => {
    const doc = read(lines("a", "", "b"));
    const under = addColumns(doc, doc[0].id, 2, "me");
    expect(body(under.blocks)).toBe(
      lines("a", OPEN, "", NEXT, "", END, "", "b"),
    );
    const inPlace = addColumns(doc, doc[1].id, 3, "me");
    expect(body(inPlace.blocks)).toBe(
      lines("a", OPEN, "", NEXT, "", NEXT, "", END, "b"),
    );
    expect(inPlace.blocks[2].id).toBe(inPlace.first);
  });

  it("leaves every line that is no mark as it was, wherever one goes", () => {
    const doc = read(
      lines(
        "# a",
        "1. b",
        OPEN,
        "- [x] c",
        "> d",
        NEXT,
        "> [!note] e",
        END,
        "[f](node:p1)",
        OPEN,
        "g",
        NEXT,
        "h",
        NEXT,
        "i",
        END,
      ),
    );
    const moving = doc.filter((b) => !isMark(b.type));
    let made = 0;
    for (const a of moving)
      for (const b of moving) {
        const all = [
          beside(doc, a.id, b.id, "left", "me"),
          beside(doc, a.id, b.id, "right", "me"),
          moveLines(doc, [a.id], b.id, false),
          moveLines(doc, [a.id], b.id, true),
        ];
        for (const next of all) {
          if (!next) continue;
          made++;
          const after = settle(doc, next);
          expect(kept(after)).toEqual(kept(doc));
          expect(strayMarks(after).size).toBe(0);
          expect(after.find((x) => x.id === a.id)).toEqual(a);
        }
      }
    expect(made).toBeGreaterThan(100);
  });
});

// An app from before these marks reads each as a line of text and a note
// as a quote, and writes a body back after a person changes one line of
// it. The bodies here were written by that reader and writer.
describe("a body an app from before the marks wrote", () => {
  const BODY = lines(
    "> [!note] 비밀번호는 **금고**에",
    OPEN,
    "## 할 일",
    "- [ ] 간판 주문  ",
    NEXT,
    "## 계약서",
    "[계약서.pdf](node:p1)",
    END,
    "진행  ",
    OPEN,
    "왼쪽",
    NEXT,
    "오른쪽",
    END,
    "끝",
  );
  const words = (markdown: string) =>
    markdown.replace(/<!-- \/?columns? -->/g, "");

  it("keeps its columns where the change was to a note", () => {
    const next = BODY.replace("에\n", "에 둠\n");
    const got = rereadMarkdown(next, read(BODY), title, "me");
    expect(got[0].type).toBe("note");
    expect(columns(got)).toHaveLength(2);
    expect(body(got)).toBe(next);
  });

  it.each([
    [
      "a to-do it joined a mark to",
      BODY.replace(`${NEXT}\n## `, `${NEXT}하기\n## `),
    ],
    [
      "a line it joined a mark to",
      BODY.replace(`진행  \n${OPEN}`, `진행  \n${OPEN}!`),
    ],
  ])("loses no words where the change was to %s", (_, next) => {
    const got = read(next);
    // The group the mark left is no group, and the other one is.
    expect(columns(got)).toHaveLength(1);
    expect(body(got)).toBe(next);
    const changed = drawnLines(got).map((b) =>
      b.text === "끝" ? { ...b, text: "끝." } : b,
    );
    const written = body(settle(drawnLines(got), changed));
    for (const word of words(next).split(/\s+/).filter(Boolean))
      expect(written).toContain(word);
  });
});
