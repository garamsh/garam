import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

import { expect, test } from "vitest";

// A version of the app from before the calls that wait for a press still
// opens this hub, and would make a call the owner had set to be asked. So
// no screen of this one sets that value (ADR-0395).
test("no screen sets whether a connector asks", () => {
  const src = resolve(__dirname, "..");
  const callers = readdirSync(src, { recursive: true, encoding: "utf8" })
    .filter((file) => /\.tsx?$/.test(file) && !/\.test\./.test(file))
    .filter((file) =>
      /\.SetAsks\b|setConnectorAsks/.test(
        readFileSync(resolve(src, file), "utf8"),
      ),
    );

  expect(callers).toEqual([]);
});
