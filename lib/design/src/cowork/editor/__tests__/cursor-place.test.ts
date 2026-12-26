// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import { bodyOffset, drawnPlace, shifted } from "../cursor-place";
import { fromMarkdown, layOut } from "../markdown";

const body = "## 제목\n- **굵은** 글\n\n끝 <b>";
const { lines, markdown } = layOut(fromMarkdown(body, "me"), () => "");

describe("cursor-place", () => {
  it("counts the marks of a line as no drawn character", () => {
    expect(markdown).toBe(body);
    const at = body.indexOf(" 글");
    expect(drawnPlace(lines, at)).toEqual({ id: lines[1].block.id, drawn: 2 });
    expect(bodyOffset(lines[1], 3)).toBe(at + 1);
  });

  it("puts a position back where it was taken from", () => {
    for (const line of lines)
      for (const run of line.runs)
        for (let i = 1; i <= run.text.length; i++) {
          const at = line.at + run.at + i;
          const place = drawnPlace(lines, at)!;
          expect(place.id).toBe(line.block.id);
          expect(bodyOffset(line, place.drawn)).toBe(at);
        }
  });

  it("keeps an empty line's position on that line", () => {
    const at = lines[2].at;
    expect(drawnPlace(lines, at)).toEqual({ id: lines[2].block.id, drawn: 0 });
    expect(bodyOffset(lines[2], 0)).toBe(at);
  });

  it("holds a position beside an edit where it is", () => {
    expect(shifted("abcdef", "abXYcdef", 1)).toBe(1);
    expect(shifted("abcdef", "abXYcdef", 4)).toBe(6);
    expect(shifted("abXYcdef", "abcdef", 3)).toBe(2);
  });
});
