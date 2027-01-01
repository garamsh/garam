import { expect, test } from "vitest";

import { fill, objectParticle, subjectParticle } from "./josa";

test("picks the object particle by how the name ends", () => {
  expect(["가람", "바다", "팀 3", "팀 2", "Acme"].map(objectParticle)).toEqual([
    "을",
    "를",
    "을",
    "를",
    "을(를)",
  ]);
});

test("picks the subject particle by how the name ends", () => {
  expect(["샘", "지수", "팀 3", "Acme"].map(subjectParticle)).toEqual([
    "이",
    "가",
    "이",
    "이(가)",
  ]);
});

test("chooses the particle a message writes both of", () => {
  const said = (text: string, name: string) => fill(text, { name });
  expect(
    ["Codex", "Claude Code", "Slack", "가람", "Acme"].map((name) =>
      said("{name}이(가)", name),
    ),
  ).toEqual(["Codex가", "Claude Code가", "Slack이", "가람이", "Acme이(가)"]);
  expect(said("{name}을(를), {name}은(는)", "Notion")).toBe(
    "Notion을, Notion은",
  );
  expect(said("{name}과(와) {name}와(과)", "지수")).toBe("지수와 지수와");
  expect(
    ["서울", "샘", "바다", "0.1.7", "0.1.0", "Acme"].map((name) =>
      said("{name}(으)로", name),
    ),
  ).toEqual([
    "서울로",
    "샘으로",
    "바다로",
    "0.1.7로",
    "0.1.0으로",
    "Acme(으)로",
  ]);
  expect(said("{other}이(가)", "x")).toBe("{other}이(가)");
});
