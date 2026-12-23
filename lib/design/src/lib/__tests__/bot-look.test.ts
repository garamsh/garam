import { describe, expect, it } from "vitest";

import {
  BOT_CHARACTERS,
  type BotLook,
  defaultBotLook,
  lookOfAnswer,
  parseBotLook,
} from "../bot-look";
import drawn from "./drawn-looks.json";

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

describe("parseBotLook", () => {
  // The desktop app tells garam the look it draws, worked out in Go,
  // and its test reads the same cases.
  it.each(drawn)("draws $id with $saved as the desktop app says", (c) => {
    expect(parseBotLook(c.saved, c.id)).toEqual(c.look);
  });

  const saved: BotLook = {
    color: "rose",
    head: null,
    face: "glasses",
    tool: "pencil",
  };

  it("reads a saved look back, empty slots included", () => {
    expect(parseBotLook(JSON.stringify(saved), "bot-2")).toEqual(saved);
  });

  it.each(["", "not json", "null", '"rose"'])(
    "gives the bot's default look for %j",
    (text) => {
      expect(parseBotLook(text, "bot-2")).toEqual(defaultBotLook("bot-2"));
    },
  );

  it("replaces only the parts the kit does not hold", () => {
    const text = JSON.stringify({ ...saved, head: "crown" });
    expect(parseBotLook(text, "bot-2")).toEqual({
      ...saved,
      head: defaultBotLook("bot-2").head,
    });
  });
});

describe("lookOfAnswer", () => {
  // The default look of bot-2 wears a hard hat and holds a wrench.
  it.each([{ color: "rose" }, { color: "rose", head: null, tool: null }])(
    "leaves a slot garam left out empty, and takes none from the default",
    (answered) => {
      expect(lookOfAnswer(answered, "bot-2")).toEqual({
        color: "rose",
        head: null,
        face: null,
        tool: null,
      });
    },
  );

  it("takes a part this kit does not hold from the default look", () => {
    const { color, head } = defaultBotLook("bot-2");
    expect(
      lookOfAnswer({ color: "plaid", head: "crown", tool: "pencil" }, "bot-2"),
    ).toEqual({ color, head, face: null, tool: "pencil" });
  });
});
