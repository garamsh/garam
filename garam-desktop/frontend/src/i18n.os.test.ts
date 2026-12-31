import { afterEach, expect, it } from "vitest";

import { macWords, nameComputer, translate } from "./i18n";
import { en, type Word } from "./messages.en";
import { ko } from "./messages.ko";

afterEach(() => nameComputer("linux"));

const every = (language: "en" | "ko") =>
  (Object.keys(en) as Word[]).map((word) => translate(language, word));

it("calls the computer a Mac with the particle that fits it", () => {
  expect(macWords("이 PC가 이 PC는 이 PC를 이 PC와 이 PC로 이 PC에서")).toBe(
    "이 Mac이 이 Mac은 이 Mac을 이 Mac과 이 Mac으로 이 Mac에서",
  );
  expect(macWords("This PC, this PC and your PC, not another PC")).toBe(
    "This Mac, this Mac and your Mac, not another PC",
  );
  expect(macWords("다른 PC를 고르세요")).toBe("다른 PC를 고르세요");
});

it("leaves no wrong particle in any sentence that names this PC", () => {
  const named = Object.values(ko).filter((text) => text.includes("이 PC"));
  expect(named.length).toBeGreaterThan(100);
  for (const text of named) {
    const mac = macWords(text);
    expect(mac).not.toContain("이 PC");
    expect(mac).not.toMatch(/이 Mac(가|는|를|와|로|라|나|였|여서|야|랑)/);
  }
});

it("says nothing of a keyring or the Secret Service off Linux", () => {
  for (const os of ["darwin", "windows"]) {
    nameComputer(os);
    for (const language of ["en", "ko"] as const)
      for (const text of every(language))
        expect(text).not.toMatch(/keyring|Secret Service|GNOME|키링/i);
  }
  nameComputer("linux");
  expect(translate("en", "secrets.noKeyring")).toContain("GNOME Keyring");
});

it("keeps the app's own words on Linux and Windows", () => {
  nameComputer("darwin");
  expect(every("en").some((text) => /\bthis PC\b/i.test(text))).toBe(false);
  nameComputer("windows");
  expect(every("en").some((text) => /\bthis PC\b/i.test(text))).toBe(true);
});
