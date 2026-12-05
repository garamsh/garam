import { describe, expect, it } from "vitest";

import { BOT_STATUS } from "../bot-status";

describe("BOT_STATUS", () => {
  it("gives each state of a bot its word and colour", () => {
    expect(
      Object.values(BOT_STATUS).map(({ label, tone }) => [label, tone]),
    ).toEqual([
      ["Working", "ok"],
      ["Starting", "accent"],
      ["Not responding", "danger"],
      ["Setup failed", "danger"],
      ["Place offline", "neutral"],
      ["Not placed", "neutral"],
      ["Stopped", "neutral"],
      ["No report yet", "neutral"],
    ]);
  });
});
