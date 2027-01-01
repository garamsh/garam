import { toMarkdown } from "@garam/design/cowork/editor/markdown";
import { codeOf, refusalOf } from "@garam/design/cowork/port/port";
import { expect, test, vi } from "vitest";

import { NodeType } from "../core/coworkCore";
import { COMMENTS_POLL } from "./coworkLive";
import { coworkPort } from "./coworkPort";
import { refused as refusedWith } from "./coworkRefusal";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { TASK_WAIT } from "../core/tasks";

const port = (space: ReturnType<typeof fakeCowork>) =>
  coworkPort(
    space,
    "",
    () => "owner",
    (id) => id,
  );

test("a line keeps its ID and what it was read from when the body changes elsewhere", async () => {
  const space = fakeCowork([
    coworkNode("Readme", NodeType.NodePage, {
      body: "<!-- bot loa: look -->\n* one\n* two",
    }),
  ]);
  const p = port(space);
  const first = await p.getPage("n-Readme");

  space.nodes[0] = {
    ...space.nodes[0],
    body: "new\n<!-- bot loa: look -->\n* one\n* two",
  };
  const next = await p.getPage("n-Readme");

  expect(next.blocks.slice(1).map((b) => b.id)).toEqual(
    first.blocks.map((b) => b.id),
  );
  expect(next.blocks[1].type).toBe("hidden");
  expect(toMarkdown(next.blocks, () => "")).toBe(space.nodes[0].body);
});

test("a write refused as made over an old version is told apart as stale", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  const p = port(space);

  const refusal = await p
    .changePage("n-Readme", { title: "Late" }, 0)
    .then(() => undefined, refusalOf);

  expect(refusal).toBe("stale");
});

test("a write refused as changing nothing says so by its code", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  space.pages.change = async () => {
    throw new Error("this changes nothing", {
      cause: { code: "document.no_change" },
    });
  };

  const refusal = await port(space)
    .changePage("n-Readme", { title: "Readme " }, 1)
    .then(() => undefined, codeOf);

  expect(refusal).toBe("document.no_change");
});

test("# offers pages by title, telling two of one name apart, and @ offers people", async () => {
  const space = fakeCowork([
    coworkNode("Work", NodeType.NodeDrawer),
    coworkNode("Work/Plan", NodeType.NodePage),
    coworkNode("A plan", NodeType.NodePage),
    coworkNode("Plan", NodeType.NodePage),
  ]);
  const p = port(space);
  await p.all();

  expect(await p.findPages("plan")).toEqual([
    { id: "n-Work/Plan", name: "Plan", where: "n-Work" },
    { id: "n-Plan", name: "Plan" },
    { id: "n-A_plan", name: "A plan" },
  ]);
  const [someone] = await space.people();
  expect(await p.findPeople(someone.name.slice(0, 2))).toContainEqual({
    id: someone.id,
    name: someone.name,
  });
});

test("what is found below a folder says which is a file", async () => {
  const space = fakeCowork([
    coworkNode("Work", NodeType.NodeDrawer),
    coworkNode("Work/Scan", NodeType.NodeFile),
    coworkNode("Work/Scan notes", NodeType.NodePage),
  ]);
  const p = port(space);
  await p.all();

  expect(await p.searchUnder!("n-Work", "scan")).toEqual([
    { id: "n-Work/Scan", name: "Scan", file: true },
    { id: "n-Work/Scan_notes", name: "Scan notes" },
  ]);
});

test("a property of a kind this build has no screen for is kept as unknown", async () => {
  const space = fakeCowork([coworkNode("Work", NodeType.NodeDrawer)]);
  await space.pages.setSheet(
    "n-Work",
    {
      properties: [{ id: "x", name: "Later", kind: "rating" } as never],
      views: [],
    },
    1,
  );

  const page = await port(space).getPage("n-Work");

  expect(page.sheet).toEqual([{ id: "x", name: "Later", kind: "unknown" }]);
});

test("a sheet's properties and its untouched table put no view on a page, and a view put first does", async () => {
  const space = fakeCowork([coworkNode("Work", NodeType.NodePage)]);
  const table = { id: "table", name: "table", layout: "table" };
  const read = async (views: object[]) => {
    const { version } = await space.pages.get("n-Work");
    await space.pages.setSheet(
      "n-Work",
      {
        properties: [{ id: "x", name: "Budget", kind: "number" } as never],
        views: views as never,
      },
      version,
    );
    return (await port(space).getPage("n-Work")).collection;
  };

  expect(await read([table])).toBe(false);
  expect(await read([{ ...table, id: "board", layout: "board" }, table])).toBe(
    true,
  );
});

test("saving the grants sends each one left alone with the role it came with", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  const p = port(space);
  const roles = ["view", "comment", "edit", "manage"] as const;
  await p.setShares(
    "n-Readme",
    roles.map((role) => ({ who: role, role })),
  );

  await p.setShares("n-Readme", [
    ...(await p.listShares("n-Readme")),
    { who: "new", role: "edit" },
  ]);

  expect(space.sharings.get("n-Readme")?.shares?.map((s) => s.role)).toEqual([
    ...roles,
    "edit",
  ]);
});

test("a grant of one page alone is written back as one, whatever else is written", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  const set = vi.spyOn(space, "setShares");
  const p = port(space);
  await p.setShares("n-Readme", [
    { who: "bot", role: "edit", pageOnly: true },
    { who: "minji", role: "view" },
  ]);

  const [bot, minji] = await p.listShares("n-Readme");
  await p.setShares("n-Readme", [
    { ...bot, role: "comment" },
    minji,
    { who: "new", role: "edit" },
  ]);

  expect(set.mock.calls[1][1]).toEqual([
    { recipient: "bot", role: "comment", pageOnly: true },
    { recipient: "minji", role: "view" },
    { recipient: "new", role: "edit" },
  ]);
});

test("the narrowing goes with a write of the grants only where it is said", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  const set = vi.spyOn(space, "setShares");
  const p = port(space);

  await p.setShares("n-Readme", []);
  await p.setShares("n-Readme", [], true);

  expect(set.mock.calls.map((c) => (c as unknown[])[2])).toEqual([
    undefined,
    true,
  ]);
});

test("grants that cannot be read are an error, not an empty list", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  space.sharing = async () => {
    throw new Error("unreachable");
  };

  await expect(port(space).listShares("n-Readme")).rejects.toThrow(
    "unreachable",
  );
});

test("a page the person may no longer read is held no more", async () => {
  const space = fakeCowork([
    coworkNode("Plan", NodeType.NodePage),
    coworkNode("Readme", NodeType.NodePage),
  ]);
  const p = port(space);
  await p.all();
  await p.getPage("n-Plan");
  space.pages.get = async () => {
    throw new Error("you may not read this page", { cause: { status: 403 } });
  };

  await expect(p.getPage("n-Plan")).rejects.toThrow();

  expect((await p.findPages("")).map((found) => found.id)).toEqual([
    "n-Readme",
  ]);
});

test("a page not saved yet has nobody it is shared with, and no other failure says so", async () => {
  const space = fakeCowork([
    coworkNode("", NodeType.NodePage),
    coworkNode("Readme", NodeType.NodePage),
  ]);
  const refused = (status: number) => async () => {
    throw Object.assign(new Error("refused"), { status });
  };
  const p = port(space);
  await p.getPage("n-");
  await p.getPage("n-Readme");

  space.sharing = refused(404);
  expect(await p.listShares("n-")).toEqual([]);
  await expect(p.listShares("n-Readme")).rejects.toThrow("refused");
  space.sharing = refused(500);
  await expect(p.listShares("n-")).rejects.toThrow("refused");
});

test("a page that is a task is left out of the pages offered to # and listed without tasks", async () => {
  const space = fakeCowork([
    coworkNode("Plan", NodeType.NodePage),
    coworkNode("Plan the launch", NodeType.NodeTodo, {
      properties: { assignee: "owner" },
    }),
    coworkNode("Plan the launch/Checklist"),
  ]);
  const p = port(space);
  await p.all();
  expect(
    await p.listPages("n-Plan_the_launch", { withoutTasks: true }),
  ).toEqual([]);

  expect(await p.findPages("plan")).toEqual([{ id: "n-Plan", name: "Plan" }]);
  const listed = await p.listPages(null, { withoutTasks: true });
  expect(listed.map((one) => one.id)).toEqual(["n-Plan"]);
});

test.each([
  ["an organization's page", "server", 1],
  ["a page of this PC, which its own watch tells of", "pc", 0],
] as const)("a comment said elsewhere reaches %s", async (_, storage, told) => {
  vi.useFakeTimers();
  try {
    const space = fakeCowork([coworkNode("Plan", NodeType.NodePage)], storage);
    let revision = 1;
    const get = space.pages.get;
    space.pages.get = async (id) => ({
      ...(await get(id)),
      commentsState: { open: 1, revision },
    });
    const list = space.pages.list;
    space.pages.list = async (trashed) => {
      const read = await list(trashed);
      return {
        ...read,
        pages: read.pages.map((one) => ({
          ...one,
          commentsState: { open: 1, revision },
        })),
      };
    };
    const p = port(space);
    await p.getPage("n-Plan");
    const changed = vi.fn();
    const live = p.openLive!("n-Plan", changed, () => {});

    await vi.advanceTimersByTimeAsync(COMMENTS_POLL);
    expect(changed).not.toHaveBeenCalled();
    revision = 2;
    // The tree read again first must not take the news from the page.
    await p.listPages(null);
    await vi.advanceTimersByTimeAsync(COMMENTS_POLL);
    expect(changed).toHaveBeenCalledTimes(told);

    live.close();
    revision = 3;
    await vi.advanceTimersByTimeAsync(COMMENTS_POLL);
    expect(changed).toHaveBeenCalledTimes(told);
  } finally {
    vi.useRealTimers();
  }
});

test("an open page is not asked again while the read before is out", async () => {
  vi.useFakeTimers();
  try {
    const space = fakeCowork([coworkNode("Plan", NodeType.NodePage)], "server");
    const p = port(space);
    await p.getPage("n-Plan");
    const get = vi.fn(() => new Promise<never>(() => {}));
    space.pages.get = get;
    const live = p.openLive!(
      "n-Plan",
      () => {},
      () => {},
    );

    await vi.advanceTimersByTimeAsync(COMMENTS_POLL * 2);
    expect(get).toHaveBeenCalledTimes(1);
    // A read that waited too long is given up and the next is asked.
    await vi.advanceTimersByTimeAsync(TASK_WAIT + COMMENTS_POLL);
    expect(get).toHaveBeenCalledTimes(2);

    live.close();
  } finally {
    vi.useRealTimers();
  }
});

test("a folder is a marked page, and a server that drops the mark is told of", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  const stored = await space.pages.get("n-Readme");
  const marked = { ...stored, sheet: { ...stored.sheet, folder: true } };
  space.pages.createFolder = vi.fn(async () => marked);
  const p = port(space);

  expect((await p.createPage(null, undefined, { folder: true })).folder).toBe(
    true,
  );

  space.pages.createFolder = vi.fn(async () => stored);
  await expect(
    p.createPage(null, undefined, { folder: true }),
  ).rejects.toMatchObject({ code: "cowork.folder_unknown" });
});

test("a list in an order of its own is asked of the core", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)]);
  space.pages.queryView = vi.fn(async () => []);
  const p = port(space);

  await p.queryView("n-Readme", "list", {
    sort: { by: "size", desc: true },
  });

  expect(space.pages.queryView).toHaveBeenCalledWith("n-Readme", "list", {
    property: ".size",
    direction: "descending",
  });
});

test("a list view on the sheet takes the place of the one kept here and of no other choice", async () => {
  const space = fakeCowork([coworkNode("Papers", NodeType.NodePage)]);
  const p = port(space);
  await p.getPage("n-Papers");
  p.choose("n-Papers", { view: "list", group: "assignee", columns: ["a"] });

  await space.pages.setSheet(
    "n-Papers",
    {
      folder: true,
      properties: [],
      views: [{ id: "list", name: "list", layout: "list" }],
    } as never,
    1,
  );
  const page = await p.getPage("n-Papers");

  expect(page.view).toBe("list");
  expect(page.group).toBe("assignee");
  expect(page.columns).toEqual(["a"]);
});

test("what one account picked for a list is not another's on this PC", async () => {
  const space = fakeCowork([coworkNode("Papers", NodeType.NodePage)]);
  const of = (account: string) =>
    coworkPort(
      space,
      "acme",
      () => account,
      (id) => id,
      account,
    );
  const sam = of("grn:user:sam");
  await sam.getPage("n-Papers");
  sam.sorts.write("n-Papers", { by: "title", desc: true });
  sam.choose("n-Papers", { group: "assignee" });
  const kim = of("grn:user:kim");

  expect(kim.sorts.read("n-Papers")).toBeUndefined();
  expect((await kim.getPage("n-Papers")).group).toBeUndefined();
  expect((await of("grn:user:sam").getPage("n-Papers")).group).toBe("assignee");
});

// What the upload of a file waits by, where the core says to make a call
// later.
test("a refusal keeps the numbers the core says of it", () => {
  const error = new Error("later", {
    cause: {
      status: 429,
      code: "cowork.pieces_held",
      params: { retryAfter: "2000" },
    },
  });
  expect(() => refusedWith(error)).toThrow(
    expect.objectContaining({ status: 429, retryAfter: 2000 }),
  );
});
