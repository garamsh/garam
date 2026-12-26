import { describe, expect, it } from "vitest";

import { movedNotice } from "../moved";

const t = (word: string, vars?: Record<string, string | number>) =>
  vars ? `${word} ${vars.place}` : word;
const said = (changesAccess: boolean, role: "edit" | "manage") =>
  movedNotice(t, { changesAccess }, role, "Plans");

describe("what is said after a move", () => {
  it("says nothing where access did not change", () => {
    expect(said(false, "manage")).toBeNull();
  });

  it("offers the way back from a change of access to a manager alone", () => {
    expect(said(true, "manage")).toEqual({
      text: "moved.access Plans",
      undo: true,
    });
    expect(said(true, "edit")).toEqual({
      text: "moved.access Plans. moved.manager",
      undo: false,
    });
  });
});
