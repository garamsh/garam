import { describe, expect, test } from "vitest";

// The table is the hub's matching's too.
import table from "../../../../skilltext/testdata/fit.json";
import { fit } from "../fit";

describe("fit", () => {
  test.each(table)("$name", ({ abouts, texts, want }) => {
    const bots = abouts.map((about, at) => ({ about, at }));
    const skills = texts.map((name, at) => ({ name, summary: "", at }));
    expect(fit(bots, skills).map((one) => [one.skill.at, one.bot.at])).toEqual(
      want,
    );
  });
});
