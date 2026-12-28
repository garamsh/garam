import { afterEach, describe, expect, it, vi } from "vitest";

import { intlLocale } from "../locale";

afterEach(() => vi.restoreAllMocks());

const computer = (language: string) =>
  vi.spyOn(navigator, "language", "get").mockReturnValue(language);

describe("intlLocale", () => {
  it.each(["c", "C.UTF-8", "", "en_US.UTF-8"])(
    "writes in English where the computer says %j",
    (language) => {
      computer(language);

      expect(intlLocale()).toBe("en");
    },
  );

  it("takes the app's language over the computer's", () => {
    computer("en-US");

    expect(intlLocale("ko")).toBe("ko");
    expect(intlLocale()).toBe("en-US");
  });
});
