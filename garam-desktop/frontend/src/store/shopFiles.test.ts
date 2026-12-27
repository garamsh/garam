import { describe, expect, it } from "vitest";
import type { Word } from "../messages.en";

import { translate } from "../i18n";
import { sizeText } from "./shopFiles";

describe("sizeText", () => {
  it.each(["en", "ko"] as const)("words a size in the units of %s", (words) => {
    const t = (word: Word, values?: Record<string, string | number>) =>
      translate(words, word, values);

    expect(sizeText(t, 512)).toContain("512");
    expect(sizeText(t, 2048)).toBe("2.0 KiB");
    expect(sizeText(t, 5 * 1024 * 1024)).toBe("5.0 MiB");
  });

  it("says bytes in Korean for a small file", () => {
    const t = (word: Word, values?: Record<string, string | number>) =>
      translate("ko", word, values);

    expect(sizeText(t, 10)).toBe("10 바이트");
  });
});
