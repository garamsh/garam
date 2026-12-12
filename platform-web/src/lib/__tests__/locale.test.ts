import { describe, expect, it } from "vitest";

import { resolveLocale } from "@/lib/locale";

describe("resolveLocale", () => {
  it("takes the first language it words itself in", () => {
    expect(resolveLocale("ko-KR,ko;q=0.9,en;q=0.8")).toBe("ko");
    expect(resolveLocale("fr,en-US;q=0.8")).toBe("en");
    expect(resolveLocale("ja,ko;q=0.5")).toBe("ko");
  });

  it("answers English where nothing names either", () => {
    expect(resolveLocale(null)).toBe("en");
    expect(resolveLocale("fr,de;q=0.5")).toBe("en");
  });
});
