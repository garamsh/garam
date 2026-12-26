import { expect, test } from "vitest";

import { pageTitle } from "../title";

const word = (name: string) => `word:${name}`;

test("the skills' page goes by the screen's word, another by its title", () => {
  expect(pageTitle({ title: "kept", reserved: "skills" }, word)).toBe(
    "word:skills",
  );
  expect(pageTitle({ title: "Plans" }, word)).toBe("Plans");
  expect(pageTitle({ title: "" }, word)).toBe("word:untitled");
  expect(pageTitle(undefined, word)).toBe("word:untitled");
});
