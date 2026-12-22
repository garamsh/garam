import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { plain } from "../blocks";
import { Editable } from "../editable";
import { fromMarkdown } from "../markdown";

// What a page's body may hold when someone means harm by it.
const BODIES = [
  '[x](https://a"onfocus="alert(1)"autofocus=")',
  "[x](https://a'onfocus='alert(1)')",
  '[x](https://a"><img/src=x/onerror=alert(1)>)',
  '[x](#/p/a"onclick="alert(1))',
  '[x](node:a"onclick="alert(1))',
  '[@x](person:a"onclick="alert(1))',
  "[x](javascript:alert(1))",
  "[x](JaVaScRiPt:alert(1))",
  "[x](data:text/html,<script>alert(1)</script>)",
  "[x](vbscript:alert(1))",
  "[<img src=x onerror=alert(1)>](https://a.b)",
  "<script>alert(1)</script>",
  "<img src=x onerror=alert(1)>",
  "**<svg onload=alert(1)>**",
  "`<iframe src=javascript:alert(1)>`",
  "&lt;img src=x onerror=alert(1)&gt;",
];

// What a line's HTML may hold when the app's own store was written by
// someone who means harm.
const LINES = [
  "<img src=x onerror=alert(1)>",
  "<svg><script>alert(1)</script></svg>",
  '<a href="javascript:alert(1)">x</a>',
  '<a href="https://a.b" onclick="alert(1)">x</a>',
  '<b onmouseover="alert(1)" style="position:fixed">x</b>',
  '<iframe srcdoc="<script>alert(1)</script>"></iframe>',
  "<math><mi//xlink:href='data:x,<script>alert(1)</script>'>",
  "<style>*{display:none}</style>",
  '<form action="https://a.b"><button>x</button></form>',
];

const ELEMENTS = ["A", "B", "I", "S", "CODE", "BR", "SPAN"];
const ATTRIBUTES = ["href", "contenteditable", "data-chip", "data-id"];
const HREF = /^(https?:|mailto:|#\/p\/)/;

const expectHarmless = (root: Element) => {
  for (const el of root.querySelectorAll("*")) {
    expect(ELEMENTS).toContain(el.tagName);
    for (const a of el.attributes) expect(ATTRIBUTES).toContain(a.name);
    if (el.hasAttribute("href")) expect(el.getAttribute("href")).toMatch(HREF);
  }
};

const draw = (html: string) =>
  render(<Editable html={html} onChange={() => {}} />).getByRole("textbox");

describe("a body written to do harm", () => {
  it.each(BODIES)("draws %s as words and safe links alone", (md) => {
    const [line] = fromMarkdown(md, "me");
    // Read as any screen reads it, with no help from the line itself.
    const doc = new DOMParser().parseFromString(line.text, "text/html");
    expectHarmless(doc.body);
    expectHarmless(draw(line.text));
  });

  it("still draws a link whose address is safe", () => {
    const [line] = fromMarkdown("[x](https://a.b/?q=1&r=2)", "me");
    const a = draw(line.text).querySelector("a");
    expect(a).toHaveAttribute("href", "https://a.b/?q=1&r=2");
  });

  it.each(LINES)("draws a kept line %s without its harm", (html) => {
    expectHarmless(draw(html));
  });

  it("keeps the marks of a kept line", () => {
    const html = '<b>a</b> <code>b</code> <a href="https://a.b">c</a>';
    expect(draw(html).innerHTML).toBe(html);
  });

  it("runs nothing when a line is read as words", () => {
    (globalThis as { ran?: boolean }).ran = false;
    const made: string[] = [];
    const create = document.createElement.bind(document);
    document.createElement = ((tag: string) => {
      const el = create(tag);
      made.push(tag);
      return el;
    }) as typeof document.createElement;
    try {
      expect(plain("a<img src=x onerror=ran=true>b")).toBe("ab");
    } finally {
      document.createElement = create as typeof document.createElement;
    }
    // An element of the live document fetches and runs what it is
    // given even while it is not shown.
    expect(made).toEqual([]);
  });
});
