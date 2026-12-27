import { existsSync, readFileSync } from "node:fs";
import { expect, it } from "vitest";

import * as approval from "./approval";

const root = new URL("..", import.meta.url);
const { exports } = JSON.parse(
  readFileSync(new URL("package.json", root), "utf8"),
) as { exports: Record<string, string> };

it("lets a caller reach what is listed, and no part of an approval", () => {
  for (const [name, path] of Object.entries(exports)) {
    expect(name).not.toContain("*");
    expect(existsSync(new URL(path, root)), path).toBe(true);
    expect(path).not.toMatch(/approval-steps|hpke|testing|\.test\./);
  }
  expect(Object.keys(approval).sort()).toEqual([
    "beginNumbers",
    "joined",
    "sendChallenge",
    "showCode",
  ]);
});
