import { expect, test } from "vitest";

import { objectParticle, subjectParticle } from "./josa";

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
