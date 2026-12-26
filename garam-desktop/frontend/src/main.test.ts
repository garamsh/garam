import { expect, test } from "vitest";

import main from "./main.tsx?raw";

// The entry renders the whole app into the document, so it is read
// rather than run.
test("the entry takes the runtime's key before anything else", () => {
  const [first] = main.split("\n").filter((line) => line.startsWith("import "));

  expect(first).toBe('import "./runtimeKey.js";');
});
