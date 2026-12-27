import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { expectTouchSized, makePage, mount } from "../../../testing/cowork";
import { memoryFiles } from "../../../testing/files";
import type { CollectionActions } from "../../collection/actions";
import { Collection } from "../../collection/collection";
import type { FilePort } from "../../files/port";
import type { Page } from "../../port/model";
import { AT_ONCE, enter } from "../gate";
import { kindOf, saidKind } from "../kinds";
import { MOST } from "../preview";

const actions = (over: Partial<CollectionActions> = {}) =>
  ({
    go: vi.fn(),
    create: vi.fn(async () => "new"),
    showView: vi.fn(),
    setView: vi.fn(),
    setTitle: vi.fn(),
    ...over,
  }) as unknown as CollectionActions;

const inside = (id: string, over: Partial<Page> = {}) =>
  makePage(id, { parent: "col", title: id, ...over });

const file = (id: string, type: string, size = 10) =>
  inside(id, { file: { type, size } });

const show = (
  items: Page[],
  a = actions(),
  port: FilePort = memoryFiles().port,
  readOnly = false,
  counts: Record<string, number> = {},
) =>
  mount(
    <Collection
      page={makePage("col", { folder: true, collection: true, view: "list" })}
      items={items}
      counts={counts}
      readOnly={readOnly}
      actions={a}
    />,
    { files: port },
  );

const cards = () =>
  within(screen.getByRole("list"))
    .queryAllByRole("button")
    .map((b) => b.textContent)
    .filter((t) => t && t !== "folder.dropHere" && !t.startsWith("row."));

const things = [
  inside("notes"),
  inside("sub", { folder: true }),
  file("photo", "image/png"),
  file("site", "text/html"),
  file("sums", "text/csv"),
];

describe("what a card is called", () => {
  it("is told by the page's mark and the file's type", () => {
    expect(things.map(kindOf)).toEqual([
      "page",
      "folder",
      "photo",
      "web",
      "document",
    ]);
    expect(saidKind(file("a", "application/pdf"))).toBe("pdf");
    expect(saidKind(things[4])).toBe("sheet");
  });
});

describe("a folder as cards", () => {
  it("says how many pages a folder holds, and no number for none", () => {
    show(
      [inside("full", { folder: true }), inside("bare", { folder: true })],
      actions(),
      memoryFiles().port,
      false,
      { full: 9, bare: 0 },
    );
    expect(screen.getByText("folder.holds n=9")).toBeInTheDocument();
    expect(screen.queryByText("folder.holds n=0")).toBeNull();
    // The other card and the filter's chip.
    expect(screen.getAllByText("folder.kind.folder")).toHaveLength(2);
  });

  it("opens as cards, each opening what it holds", async () => {
    const a = actions();
    const { container } = show(things, a);
    expect(cards()).toEqual(["notes", "sub", "photo", "site", "sums"]);
    expectTouchSized(container);
    await userEvent.click(screen.getByRole("button", { name: "sub" }));
    expect(a.go).toHaveBeenCalledWith("sub");
  });

  it("is a list where its person picked one, and keeps the pick", async () => {
    const write = vi.fn();
    const a = actions({ layouts: { read: () => undefined, write } });
    show(things, a);
    await userEvent.click(screen.getByRole("button", { name: "folder.list" }));
    expect(write).toHaveBeenCalledWith("col", "list");
    expect(screen.queryByText("folder.dropHere")).toBeNull();
    expect(screen.getByRole("button", { name: "folder.list" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
  });

  it("narrows to a kind the folder holds, and offers no other", async () => {
    show([things[0], things[2]]);
    const filter = screen.getByRole("group", { name: "folder.filter" });
    expect(
      within(filter)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["folder.kind.all", "folder.kind.page", "folder.kind.photo"]);
    await userEvent.click(
      within(filter).getByRole("button", { name: "folder.kind.photo" }),
    );
    expect(cards()).toEqual(["photo"]);
  });

  it("takes files from the place after the last card, from a writer", async () => {
    const { port } = memoryFiles();
    const start = vi.spyOn(port, "startUpload");
    const { container } = show([], actions(), port);
    const input =
      container.querySelector<HTMLInputElement>("input[type=file]")!;
    const pressed = vi.spyOn(input, "click");
    await userEvent.click(
      screen.getByRole("button", { name: "folder.dropHere" }),
    );
    expect(pressed).toHaveBeenCalled();
    await userEvent.upload(input, new File(["a"], "a.txt"));
    await waitFor(() => expect(start).toHaveBeenCalled());
  });

  it("offers a reader no way to add", () => {
    show(things, actions(), memoryFiles().port, true);
    for (const name of ["folder.dropHere", "folder.upload", "newPage"])
      expect(screen.queryByRole("button", { name })).toBeNull();
  });
});

describe("what a card draws", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("is read only once the card is on the screen", async () => {
    const seen: ((e: { isIntersecting: boolean }[]) => void)[] = [];
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        constructor(told: (typeof seen)[number]) {
          seen.push(told);
        }
        observe() {}
        disconnect() {}
      },
    );
    const peek = vi.fn(async () => "first line");
    show([things[0]], actions({ peek }));
    expect(peek).not.toHaveBeenCalled();
    await act(async () => seen.at(-1)!([{ isIntersecting: true }]));
    expect(peek).toHaveBeenCalledWith("notes");
    expect(await screen.findByText("first line")).toBeInTheDocument();
  });

  it("is not read of a file past the most, or of a folder", async () => {
    const { port } = memoryFiles();
    const about = vi.spyOn(port, "about");
    const peek = vi.fn(async () => "");
    show(
      [file("big", "image/png", MOST + 1), things[1]],
      actions({ peek }),
      port,
    );
    await act(async () => {});
    expect(about).not.toHaveBeenCalled();
    expect(peek).not.toHaveBeenCalled();
  });

  it("waits while six others are being read", () => {
    const started: number[] = [];
    const out = Array.from({ length: AT_ONCE + 2 }, (_, i) =>
      enter(() => started.push(i)),
    );
    expect(started).toEqual([0, 1, 2, 3, 4, 5]);
    // One that left while waiting takes no place.
    out[6]();
    out[0]();
    out[0]();
    expect(started).toEqual([0, 1, 2, 3, 4, 5, 7]);
    out.forEach((leave) => leave());
  });
});
