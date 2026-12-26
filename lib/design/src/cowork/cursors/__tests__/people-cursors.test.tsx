import { act, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makePage, mount } from "../../../testing/cowork";
import { fromMarkdown } from "../../editor/markdown";
import { Blocks, type BlocksActions } from "../../blocks/blocks";
import type { People } from "../people-cursors";

const page = makePage("pg", { blocks: fromMarkdown("first\nsecond", "me") });
const show = (people: People, readOnly = false) => {
  const none = vi.fn();
  return mount(
    <Blocks
      page={page}
      readOnly={readOnly}
      titleOf={() => undefined}
      people={people}
      actions={
        {
          go: none,
          setBlocks: none,
          setView: none,
          createPage: () => "made",
          pickPage: none,
          focusTitle: none,
        } satisfies BlocksActions
      }
      botActions={{
        bots: [],
        ask: none,
        takeBack: none,
        taskStart: () => undefined,
      }}
    />,
  );
};
const field = (words: string) =>
  screen.getAllByRole("textbox").find((el) => el.textContent === words)!;
const rowOf = (words: string) =>
  field(words).closest<HTMLElement>("[data-block]")!;
const later = () => act(() => new Promise((done) => setTimeout(done, 10)));

beforeEach(() => {
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  vi.spyOn(document, "hasFocus").mockReturnValue(true);
});

describe("other people in a page", () => {
  const mina = { id: "a", name: "Mina", color: 1, at: 8 };

  it("stand on the line their position is in, under their name", () => {
    show({ cursors: [mina], body: "first\nsecond", place: () => {} });
    expect(rowOf("second").textContent).toContain("Mina");
    expect(rowOf("first").textContent).not.toContain("Mina");
  });

  it("stay on their line where the screen is ahead of their body", () => {
    show({
      cursors: [{ ...mina, at: 4 }],
      body: "st\nsecond",
      place: () => {},
    });
    expect(rowOf("second").textContent).toContain("Mina");
  });

  it("are told where the person's caret is, and that it left", async () => {
    const place = vi.fn();
    const { unmount } = show({ cursors: [], body: "", place });
    const el = field("second");
    el.focus();
    const range = document.createRange();
    range.setStart(el.firstChild!, 2);
    range.collapse(true);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    await later();
    expect(place).toHaveBeenLastCalledWith(8, "first\nsecond");

    el.blur();
    await later();
    expect(place).toHaveBeenLastCalledWith(null, "first\nsecond");

    place.mockClear();
    unmount();
    expect(place).toHaveBeenLastCalledWith(null, "");
  });

  it("are told nothing by a person who may not write the page", async () => {
    const place = vi.fn();
    show({ cursors: [], body: "", place }, true);
    document.dispatchEvent(new Event("selectionchange"));
    await later();
    expect(place).not.toHaveBeenCalled();
  });
});
