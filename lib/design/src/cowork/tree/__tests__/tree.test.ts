import { describe, expect, it } from "vitest";

import type { Page } from "../../port/model";
import {
  ancestors,
  below,
  canEdit,
  childrenOf,
  dropPlacement,
  grantsOf,
  holdsFolder,
  isWithin,
  moveChangesAccess,
  moveTargets,
  narrowedAbove,
  type Pages,
  placement,
  roleOf,
} from "../tree";

let order = 0;
const page = (id: string, parent: string | null, over: Partial<Page> = {}) =>
  ({
    id,
    version: 1,
    parent,
    title: id,
    blocks: [],
    values: {},
    valueBy: {},
    sheet: [],
    view: "list",
    collection: false,
    order: order++,
    by: "me",
    at: 0,
    ...over,
  }) satisfies Page;

const pages: Pages = Object.fromEntries(
  [
    page("a", null),
    page("b", null),
    page("c", null),
    page("a1", "a"),
    page("a2", "a"),
    page("a11", "a1"),
    page("gone", "a", { trashed: true }),
  ].map((p) => [p.id, p]),
);
const rules = { owner: "me", orgDefault: "view" as const, teams: [] };

describe("the tree of pages", () => {
  it("lists a page's children in order, the trashed ones left out", () => {
    expect(childrenOf(pages, "a").map((p) => p.id)).toEqual(["a1", "a2"]);
    expect(childrenOf(pages, null).map((p) => p.id)).toEqual(["a", "b", "c"]);
  });

  it("gives the pages above a page, the top one first", () => {
    expect(ancestors(pages, pages.a11).map((p) => p.id)).toEqual(["a", "a1"]);
    expect(ancestors(pages, pages.a)).toEqual([]);
  });

  it("tells a page within another, itself included, and counts all that is below", () => {
    expect(isWithin(pages, "a11", "a")).toBe(true);
    expect(isWithin(pages, "a", "a")).toBe(true);
    expect(isWithin(pages, "a", "a11")).toBe(false);
    expect(below(pages, "a")).toBe(3);
  });
});

describe("a page's moves without a pointer", () => {
  it("moves up before the sibling above it, and not past the first", () => {
    expect(placement(pages, pages.c, "up")).toEqual({
      parent: null,
      before: "b",
    });
    expect(placement(pages, pages.a, "up")).toBeNull();
  });

  it("moves down before the sibling after the next, or last", () => {
    expect(placement(pages, pages.a, "down")).toEqual({
      parent: null,
      before: "c",
    });
    expect(placement(pages, pages.b, "down")).toEqual({
      parent: null,
      before: null,
    });
    expect(placement(pages, pages.c, "down")).toBeNull();
  });

  it("moves in as the last page of the sibling above it", () => {
    expect(placement(pages, pages.b, "in")).toEqual({
      parent: "a",
      before: null,
    });
    expect(placement(pages, pages.a, "in")).toBeNull();
  });

  it("moves out beside its parent, just after it", () => {
    expect(placement(pages, pages.a1, "out")).toEqual({
      parent: null,
      before: "b",
    });
    expect(placement(pages, pages.a, "out")).toBeNull();
  });
});

describe("a page dropped on another", () => {
  it("goes inside it where dropped in the middle", () => {
    expect(dropPlacement(pages, "c", pages.a, "inside")).toEqual({
      parent: "a",
      before: null,
    });
  });

  it("goes before it, or before the sibling after it, on its edges", () => {
    expect(dropPlacement(pages, "c", pages.a, "before")).toEqual({
      parent: null,
      before: "a",
    });
    expect(dropPlacement(pages, "c", pages.a, "after")).toEqual({
      parent: null,
      before: "b",
    });
  });

  it("is not a move where it would put a page where it already is", () => {
    expect(dropPlacement(pages, "b", pages.a, "after")).toEqual({
      parent: null,
      before: null,
    });
  });

  it("never goes into itself or its own subtree", () => {
    expect(dropPlacement(pages, "a", pages.a, "inside")).toBeNull();
    expect(dropPlacement(pages, "a", pages.a11, "inside")).toBeNull();
  });
});

describe("who may reach a page", () => {
  const shared: Pages = {
    ...pages,
    a: { ...pages.a, share: [{ who: "minji", role: "edit" as const }] },
    b: { ...pages.b, restricted: true, share: [] },
  };

  it("goes by the nearest page above that says anything", () => {
    expect(grantsOf(shared, shared.a11).from?.id).toBe("a");
    expect(grantsOf(shared, shared.c)).toEqual({ grants: [], from: null });
  });

  it("takes no grant of one page alone from a page above", () => {
    const alone = { who: "bot", role: "edit" as const, pageOnly: true };
    const both: Pages = {
      ...shared,
      a: { ...shared.a, share: [alone, { who: "minji", role: "edit" }] },
    };
    expect(grantsOf(both, both.a).grants).toHaveLength(2);
    expect(grantsOf(both, both.a11).grants).toEqual([
      { who: "minji", role: "edit" },
    ]);
    const only: Pages = { ...shared, a: { ...shared.a, share: [alone] } };
    expect(grantsOf(only, only.a).grants).toEqual([alone]);
    expect(grantsOf(only, only.a11)).toEqual({ grants: [], from: null });
  });

  it("gives the owner every page, a named person their grant and others the organization's role", () => {
    expect(roleOf(shared, shared.a11, "me", rules)).toBe("manage");
    expect(roleOf(shared, shared.a11, "minji", rules)).toBe("edit");
    expect(roleOf(shared, shared.a11, "loa", rules)).toBe("view");
    expect(
      roleOf(shared, shared.c, "loa", { ...rules, orgDefault: "edit" }),
    ).toBe("edit");
  });

  it("gives nothing to others on a page that narrows it", () => {
    expect(roleOf(shared, shared.b, "loa", rules)).toBeNull();
  });

  it("reaches a team's members through the team's grant, the strongest taking it", () => {
    const team = { id: "t", name: "T", members: ["loa"] };
    const grants: Pages = {
      ...pages,
      a: {
        ...pages.a,
        share: [
          { who: "t", role: "comment" as const },
          { who: "loa", role: "manage" as const },
        ],
      },
    };
    expect(roleOf(grants, grants.a1, "loa", { ...rules, teams: [team] })).toBe(
      "manage",
    );
    expect(
      roleOf(grants, grants.a1, "minji", { ...rules, teams: [team] }),
    ).toBe("view");
  });

  it("lets only edit and manage change a page", () => {
    expect(
      (["view", "comment", "edit", "manage", null] as const).map(canEdit),
    ).toEqual([false, false, true, true, false]);
  });

  it("says a move changes access where the page takes its grants from its new parent", () => {
    const moving: Pages = {
      ...shared,
      a1: { ...shared.a1 },
    };
    expect(
      moveChangesAccess(moving, "a1", null, rules, ["me", "minji", "loa"]),
    ).toBe(true);
    expect(
      moveChangesAccess(moving, "a1", "a", rules, ["me", "minji", "loa"]),
    ).toBe(false);
    expect(
      moveChangesAccess(moving, "c", "b", rules, ["me", "minji", "loa"]),
    ).toBe(true);
    expect(moveChangesAccess(moving, "c", null, rules, ["minji"])).toBe(false);
  });
});

describe("a page under a narrowed one", () => {
  const base = { title: "", order: 0 };
  const rules = {
    owner: "me",
    orgDefault: "edit" as const,
    teams: [],
  };
  const under = {
    top: {
      ...base,
      id: "top",
      parent: null,
      restricted: true,
      share: [{ who: "minji", role: "edit" }],
    },
    mid: { ...base, id: "mid", parent: "top" },
    own: {
      ...base,
      id: "own",
      parent: "mid",
      share: [{ who: "loa", role: "edit" }],
    },
  } as unknown as Parameters<typeof narrowedAbove>[0];

  it("is narrowed though it holds grants of its own", () => {
    expect(narrowedAbove(under, under.own)).toBe("top");
    expect(roleOf(under, under.own, "sena", rules)).toBeNull();
    expect(roleOf(under, under.own, "loa", rules)).toBe("edit");
  });

  it("is reached by more once moved out from under it", () => {
    expect(moveChangesAccess(under, "own", null, rules, ["sena"])).toBe(true);
    // Told by the app, where the pages above were not read.
    const told = {
      own: { ...under.own, parent: "gone", restrictedBy: "top" },
    };
    expect(moveChangesAccess(told, "own", null, rules, ["sena"])).toBe(true);
  });
});

describe("where a folder may go", () => {
  const held: Pages = Object.fromEntries(
    [
      page("plain", null),
      page("file", null, { file: { type: "text/plain", size: 1 } }),
      page("skills", null, { reserved: "skills" }),
      page("folder", null, { folder: true }),
    ].map((p) => [p.id, p]),
  );

  it("is not under a file or the skills' page", () => {
    expect(holdsFolder(held, null)).toBe(true);
    expect(holdsFolder(held, "plain")).toBe(true);
    expect(holdsFolder(held, "file")).toBe(false);
    expect(holdsFolder(held, "skills")).toBe(false);
  });

  it("offers no move there, by the choice or a drag", () => {
    const into = moveTargets(held, "folder", () => true);
    expect(into(held.skills)).toBe(false);
    expect(into(held.plain)).toBe(true);
    expect(moveTargets(held, "plain", () => true)(held.skills)).toBe(true);
    expect(dropPlacement(held, "folder", held.skills, "inside")).toBeNull();
    expect(dropPlacement(held, "plain", held.skills, "inside")).not.toBeNull();
  });
});
