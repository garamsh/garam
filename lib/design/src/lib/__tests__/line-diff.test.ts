import { describe, expect, it } from "vitest";

import { lineDiff } from "../line-diff";

const marked = (before: string, after: string) =>
  lineDiff(before, after).map(({ mark, line }) => mark + line);

describe("lineDiff", () => {
  it("keeps what both have and marks the rest", () => {
    expect(marked("a\nb\nc\nd", "a\nc\nx\nd")).toEqual([
      " a",
      "-b",
      " c",
      "+x",
      " d",
    ]);
  });

  it("marks everything of a text there was none of", () => {
    expect(marked("", "a\nb")).toEqual(["+a", "+b"]);
    expect(marked("a", "")).toEqual(["-a"]);
  });

  it("keeps the ends of texts too long to match up", () => {
    const run = (mark: string) =>
      Array.from({ length: 2001 }, (_, at) => mark + at);
    const before = ["head", ...run("a"), "tail"].join("\n");
    const after = ["head", ...run("b"), "tail"].join("\n");
    const lines = marked(before, after);
    expect(lines).toHaveLength(4004);
    expect([lines[0], lines[1], lines[2002], lines[4003]]).toEqual([
      " head",
      "-a0",
      "+b0",
      " tail",
    ]);
  });
});
