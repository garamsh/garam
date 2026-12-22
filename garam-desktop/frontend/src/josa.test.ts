import { expect, test } from "vitest";

import { objectParticle } from "./josa";

test("picks the object particle by how the name ends", () => {
  expect(["가람", "바다", "팀 3", "팀 2", "Acme"].map(objectParticle)).toEqual([
    "을",
    "를",
    "을",
    "를",
    "을(를)",
  ]);
});
