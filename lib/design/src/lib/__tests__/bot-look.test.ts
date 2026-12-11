import { describe, expect, it } from "vitest";

import { BOT_CHARACTERS, defaultBotLook } from "../bot-look";

describe("defaultBotLook", () => {
  // The expected names are pinned: a changed hash or a reordered list
  // would give every undecorated bot a new face.
  it.each([
    ["bot-1", "Loa"],
    ["bot-2", "Ops"],
    ["grn:garam::acme:agent/7f3a", "Ops"],
  ])("gives %s the same look every time", (id, character) => {
    const expected = BOT_CHARACTERS.find((c) => c.name === character)?.look;
    expect(defaultBotLook(id)).toEqual(expected);
  });

  it("spreads bots over every ready-made character", () => {
    const looks = new Set(
      Array.from({ length: 100 }, (_, i) => defaultBotLook(`bot-${i}`)),
    );
    expect(looks.size).toBe(BOT_CHARACTERS.length);
  });
});
