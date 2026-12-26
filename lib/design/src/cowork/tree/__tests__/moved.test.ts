import { describe, expect, it } from "vitest";

import { movedNotice } from "../moved";

const t = (word: string, vars?: Record<string, string | number>) =>
  vars ? `${word} ${vars.place}` : word;
const said = (
  changesAccess: boolean,
  folderNested: boolean,
  role: "edit" | "manage",
) => movedNotice(t, { changesAccess, folderNested }, role, "Plans");

describe("what is said after a move", () => {
  it("says nothing where neither access nor a folder changed", () => {
    expect(said(false, false, "manage")).toBeNull();
  });

  it("offers the way back from a change of access to a manager alone", () => {
    expect(said(true, false, "manage")).toEqual({
      text: "moved.access Plans",
      undo: true,
    });
    expect(said(true, false, "edit")).toEqual({
      text: "moved.access Plans. moved.manager",
      undo: false,
    });
  });

  it("offers anyone the way back where a folder only went under a page", () => {
    expect(said(false, true, "edit")).toEqual({
      text: "moved.nested",
      undo: true,
    });
    expect(said(true, true, "edit")?.undo).toBe(false);
  });
});
