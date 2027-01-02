import { describe, expect, it } from "vitest";

import { blocksOf, namedIn } from "./blocks";
import type { Team } from "./port";
import type { Person } from "./use-teams";

const team = (id: string) => ({ id, name: id }) as Team;
const one = (id: string, status?: Person["status"]): Person => ({
  id,
  name: id,
  bot: true,
  status,
});

describe("blocksOf", () => {
  it("puts the account's own bots before the teams", () => {
    expect(blocksOf([team("a"), team("b")], true)).toEqual([
      { kind: "mine" },
      { kind: "team", team: team("a") },
      { kind: "team", team: team("b") },
    ]);
  });

  it("draws no block for bots the account does not have", () => {
    expect(blocksOf([team("a")], false)).toEqual([
      { kind: "team", team: team("a") },
    ]);
  });
});

describe("namedIn", () => {
  it("names those at work first and three at most", () => {
    const members = [
      one("a"),
      one("b", "online"),
      one("c", "working"),
      one("d"),
    ];
    expect(namedIn(members).map(({ id }) => id)).toEqual(["c", "a", "b"]);
  });
});
