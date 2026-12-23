import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { byId, makePage, mount } from "../../../testing/cowork";
import { Palette } from "../palette";
import { findPages, findTrashed, pathOf } from "../search";
import { moveTargets } from "../../tree/tree";

const text = (t: string) => [
  { id: "b", type: "p" as const, text: t, by: "me" },
];
const now = Date.now();
const pages = byId(
  makePage("plans", { title: "Plans", at: now - 10, blocks: text("") }),
  makePage("kickoff", {
    parent: "plans",
    title: "Kickoff notes",
    at: now - 20,
    blocks: text("budget talk"),
  }),
  makePage("planet", { title: "Planet map", at: now - 30, blocks: text("") }),
  makePage("deep-plan", {
    title: "Deep plan",
    at: now - 5,
    blocks: text("<b>plan</b> inside"),
  }),
  makePage("old", { title: "Old plan", trashed: true, blocks: text("") }),
  makePage("blank", { title: "", at: now - 40, blocks: text("") }),
);

describe("finding pages", () => {
  it("lists the pages touched last where nothing is typed, at most seven", () => {
    const many = byId(
      ...Array.from({ length: 10 }, (_, i) =>
        makePage(`p${i}`, { title: `P${i}`, at: now - i }),
      ),
    );
    expect(findPages(many, "  ", "untitled").map((p) => p.id)).toEqual([
      "p0",
      "p1",
      "p2",
      "p3",
      "p4",
      "p5",
      "p6",
    ]);
  });

  it("puts a title that starts with the query before one that holds it, and that before a body that does", () => {
    expect(findPages(pages, "plan", "untitled").map((p) => p.id)).toEqual([
      "plans",
      "planet",
      "deep-plan",
    ]);
    expect(findPages(pages, "budget", "untitled").map((p) => p.id)).toEqual([
      "kickoff",
    ]);
  });

  it("reads the text of a line and not its marks", () => {
    expect(findPages(pages, "b>", "untitled")).toEqual([]);
    expect(
      findPages(pages, "plan inside", "untitled").map((p) => p.id),
    ).toEqual(["deep-plan"]);
  });

  it("finds an untitled page by the word for untitled", () => {
    expect(findPages(pages, "untitled", "Untitled").map((p) => p.id)).toEqual([
      "blank",
    ]);
  });

  it("cuts the list after leaving out what may not be picked", () => {
    const many = byId(
      ...Array.from({ length: 20 }, (_, i) =>
        makePage(`p${i}`, { title: `P${i}`, at: now - i }),
      ),
    );
    const late = (p: { id: string }) => Number(p.id.slice(1)) >= 10;
    for (const query of ["", "p1"])
      expect(findPages(many, query, "untitled", late)[0]?.id).toBe("p10");
  });

  it("leaves out pages in the trash", () => {
    expect(findPages(pages, "old", "untitled")).toEqual([]);
  });

  it("lists the trash on its own name, and else the trashed pages that match", () => {
    expect(findTrashed(pages, "tra", "Trash")).toEqual({
      all: true,
      pages: [pages.old],
    });
    expect(findTrashed(pages, "old", "Trash").pages).toEqual([pages.old]);
    expect(findTrashed(pages, "zzz", "Trash").pages).toEqual([]);
    expect(findTrashed(pages, "", "Trash")).toEqual({ all: false, pages: [] });
  });

  it("gives a page's place as the titles above it", () => {
    expect(pathOf(pages, pages.kickoff, "untitled")).toBe("Plans");
    expect(pathOf(pages, pages.plans, "untitled")).toBe("");
  });
});

function palette(over: Partial<Parameters<typeof Palette>[0]> = {}) {
  const calls = {
    close: vi.fn(),
    go: vi.fn(),
    pick: vi.fn(),
    make: vi.fn(),
    restore: vi.fn(),
    run: vi.fn(),
  };
  mount(
    <Palette
      pages={pages}
      open
      picking={false}
      close={calls.close}
      go={calls.go}
      pick={calls.pick}
      make={calls.make}
      restore={calls.restore}
      commands={[{ id: "dark", label: "Dark theme", run: calls.run }]}
      {...over}
    />,
  );
  return calls;
}

describe("Ctrl+K", () => {
  it("only tints the page behind it", () => {
    palette();
    expect(document.querySelector('[data-slot="dialog-overlay"]')).toHaveClass(
      "flat-shade",
    );
  });

  it("makes nothing where it is only asked to pick a page and given no way", async () => {
    palette({ make: undefined });
    await userEvent.type(screen.getByRole("combobox"), "A new one");
    expect(screen.queryByRole("option", { name: /newPageNamed/ })).toBeNull();
  });

  it("goes to the page chosen, and closes", async () => {
    const calls = palette();
    await userEvent.type(screen.getByRole("combobox"), "kick");
    await userEvent.click(
      screen.getByRole("option", { name: /Kickoff notes/ }),
    );
    expect(calls.go).toHaveBeenCalledWith("kickoff");
    expect(calls.close).toHaveBeenCalled();
  });

  it("answers with the page instead of going to it where it is asked to pick", async () => {
    const calls = palette({ picking: true });
    await userEvent.type(screen.getByRole("combobox"), "kick");
    await userEvent.click(
      screen.getByRole("option", { name: /Kickoff notes/ }),
    );
    expect(calls.pick).toHaveBeenCalledWith("kickoff");
    expect(calls.go).not.toHaveBeenCalled();
  });

  it("makes a page of what was typed", async () => {
    const calls = palette();
    await userEvent.type(screen.getByRole("combobox"), "A new one");
    await userEvent.click(
      screen.getByRole("option", { name: "newPageNamed name=A new one" }),
    );
    expect(calls.make).toHaveBeenCalledWith("A new one");
  });

  it("answers a page to link to, by title, where asked to pick and nothing is found", async () => {
    const calls = palette({ picking: true });
    await userEvent.type(screen.getByRole("combobox"), "Brand new");
    await userEvent.click(screen.getByRole("option", { name: /Brand new/ }));
    expect(calls.pick).toHaveBeenCalledWith({ title: "Brand new" });
  });

  it("runs a command whose name matches, and none while a page is being picked", async () => {
    const calls = palette();
    await userEvent.type(screen.getByRole("combobox"), "dark");
    await userEvent.click(screen.getByRole("option", { name: /Dark theme/ }));
    expect(calls.run).toHaveBeenCalledTimes(1);
  });

  it("offers no command while a page is being picked", () => {
    palette({ picking: true });
    expect(screen.queryByRole("option", { name: /Dark theme/ })).toBeNull();
  });

  it("brings a page back from the trash", async () => {
    const calls = palette();
    await userEvent.type(screen.getByRole("combobox"), "Old");
    await userEvent.click(
      screen.getByRole("option", { name: /restore.*Old plan/ }),
    );
    expect(calls.restore).toHaveBeenCalledWith("old");
  });

  it("says so where nothing is found, and where the trash is empty", async () => {
    palette({ pages: byId(makePage("only", { title: "Only" })) });
    await userEvent.type(screen.getByRole("combobox"), "trash");
    expect(screen.getByText("trashEmpty")).toBeVisible();
  });
});

describe("the trash in the palette", () => {
  const trash = (restore?: (id: string) => void) =>
    mount(
      <Palette
        pages={pages}
        open
        picking={false}
        close={() => {}}
        go={() => {}}
        pick={() => {}}
        make={() => {}}
        restore={restore}
        commands={[]}
        start="trash"
      />,
    );

  it("offers a writer the restore", async () => {
    const restore = vi.fn();
    trash(restore);
    await userEvent.click(
      screen.getByRole("option", { name: "restore: Old plan" }),
    );
    expect(restore).toHaveBeenCalledWith("old");
  });

  it("offers a reader none", () => {
    trash();
    expect(screen.getByRole("option", { name: "Old plan" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(screen.queryByText(/restore/)).toBeNull();
  });
});

describe("the palette narrowed or picking", () => {
  const held = byId(
    makePage("d", { title: "Drawer", drawer: true }),
    makePage("a", { title: "Alpha", parent: "d" }),
    makePage("f", { title: "Alfa.png", file: { type: "image/png", size: 1 } }),
    makePage("o", { title: "Other" }),
  );
  const palette = (over: Partial<Parameters<typeof Palette>[0]>) =>
    mount(
      <Palette
        pages={held}
        open
        picking={false}
        close={() => {}}
        go={() => {}}
        pick={() => {}}
        commands={[{ id: "c", label: "Command", run: () => {} }]}
        {...over}
      />,
    );

  it("finds under one page what the app finds there, and nothing else", async () => {
    const go = vi.fn();
    const under = vi.fn(async () => [{ id: "a", name: "Inside" }]);
    palette({ go, under, make: () => {} });
    expect(screen.queryByText("Command")).toBeNull();
    await userEvent.type(screen.getByRole("combobox"), "in");
    await userEvent.click(await screen.findByText("Inside"));
    expect(under).toHaveBeenLastCalledWith("in");
    expect(go).toHaveBeenCalledWith("a");
  });

  it("draws a file that was found as a file, below a page and among all", async () => {
    const icon = (name: string) =>
      screen
        .getByRole("option", { name: new RegExp(name) })
        .querySelector("svg")!
        .getAttribute("class");
    const under = async () => [
      { id: "a", name: "Notes" },
      { id: "b", name: "Scan", file: true },
    ];
    const { unmount } = palette({ under });
    await userEvent.type(screen.getByRole("combobox"), "n");
    await screen.findByText("Scan");
    expect(icon("Scan")).toMatch(/lucide-file(\s|$)/);
    expect(icon("Notes")).toContain("lucide-file-text");
    unmount();

    palette({
      pages: byId(
        makePage("n", { title: "Notes", blocks: text("") }),
        makePage("s", {
          title: "Scan",
          blocks: text(""),
          file: { type: "application/pdf", size: 3 },
        }),
      ),
    });
    expect(icon("Scan")).toMatch(/lucide-file(\s|$)/);
    expect(icon("Notes")).toContain("lucide-file-text");
  });

  // A search below a drawer picks no link and has missed nothing before
  // it was asked.
  it("asks to search, and says nothing was found only after looking", async () => {
    let answer: (named: []) => void = () => {};
    const under = vi.fn(() => new Promise<[]>((done) => (answer = done)));
    palette({ picking: true, under });
    const field = screen.getByRole("combobox");
    expect(field.getAttribute("placeholder")).toBe("search");
    expect(screen.queryByText("nothingFound")).toBeNull();
    await userEvent.type(field, "in");
    await waitFor(() => expect(under).toHaveBeenCalledWith("in"));
    expect(screen.queryByText("nothingFound")).toBeNull();
    answer([]);
    expect(await screen.findByText("nothingFound")).toBeTruthy();
    // Asked once the typing stopped.
    expect(under).toHaveBeenCalledTimes(1);
  });

  // What one drawer answered, late or not, is not another's.
  it("never shows one drawer what was found below another", async () => {
    let late: (named: { id: string; name: string }[]) => void = () => {};
    const first = vi.fn(async () => [{ id: "a", name: "Of the first" }]);
    const second = vi.fn(
      () =>
        new Promise<{ id: string; name: string }[]>((done) => (late = done)),
    );
    function Two() {
      const [at, setAt] = useState(0);
      return (
        <>
          <button type="button" onClick={() => setAt(at + 1)}>
            next
          </button>
          <Palette
            pages={held}
            open
            picking={false}
            close={() => {}}
            go={() => {}}
            pick={() => {}}
            commands={[]}
            under={[first, second, first][at]}
          />
        </>
      );
    }
    mount(<Two />);
    const next = screen.getByText("next");
    await userEvent.type(screen.getByRole("combobox"), "in");
    await screen.findByText("Of the first");
    fireEvent.click(next);
    expect(screen.queryByText("Of the first")).toBeNull();
    await waitFor(() => expect(second).toHaveBeenCalled());
    fireEvent.click(next);
    late([{ id: "b", name: "Of the second" }]);
    await screen.findByText("Of the first");
    expect(screen.queryByText("Of the second")).toBeNull();
  });

  it("offers where a page may go, the top among them", async () => {
    const top = vi.fn();
    const allow = moveTargets(held, "d", (p) => p.id !== "o");
    palette({ picking: true, allow, top });
    for (const not of ["Drawer", "Alpha", "Alfa.png", "Other"])
      expect(screen.queryByText(not)).toBeNull();
    await userEvent.click(screen.getByText("row.top"));
    expect(top).toHaveBeenCalled();
  });
});
