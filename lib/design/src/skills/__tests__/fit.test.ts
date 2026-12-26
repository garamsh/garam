import { describe, expect, test } from "vitest";

import { fit } from "../fit";

const bot = (name: string, about: string) => ({ name, about });
const skill = (name: string, summary = "") => ({ name, summary });

const names = (of: { skill: { name: string }; bot: { name: string } }[]) =>
  of.map((one) => `${one.skill.name}:${one.bot.name}`);

describe("fit", () => {
  test.each([
    ["no bot", [], [skill("회의록 정리")], []],
    ["no shared letters", [bot("a", "요리")], [skill("회의록 정리")], []],
    ["one shared pair", [bot("a", "회의")], [skill("회의")], []],
    [
      "two shared pairs",
      [bot("a", "회의록을 쓴다")],
      [skill("회의록")],
      ["회의록:a"],
    ],
    [
      "the bot that shares most",
      [bot("a", "메일 답장"), bot("b", "메일 답장 초안")],
      [skill("메일 답장", "초안")],
      ["메일 답장:b"],
    ],
    [
      "three at most, the closest first",
      [bot("a", "alpha bravo charlie delta")],
      [skill("alp"), skill("charlie"), skill("delta"), skill("bravo alpha")],
      ["bravo alpha:a", "charlie:a", "delta:a"],
    ],
  ])("%s", (_, bots, skills, want) => {
    expect(names(fit(bots, skills))).toEqual(want);
  });
});
