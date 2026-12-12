import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { AccountMenu } from "./AccountMenu";
import {
  type Language,
  LanguageProvider,
  parseLanguage,
  spoken,
  translate,
  useLanguage,
} from "./i18n";
import { Look } from "./Look";
import { en } from "./messages.en";
import { ko } from "./messages.ko";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// A core whose account keeps the language.
function account(kept: string) {
  const core = {
    language: vi.fn(async () => kept),
    setLanguage: vi.fn(async (language: Language) => {
      kept = language;
      return kept;
    }),
  };
  return core;
}

test("Korean says every word English does", () => {
  expect(Object.keys(ko).sort()).toEqual(Object.keys(en).sort());
  for (const [word, text] of Object.entries(ko)) {
    const holes = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();
    expect(holes(text), word).toEqual(holes(en[word as keyof typeof en]));
  }
});

test("the system's language is Korean only where the computer's is", () => {
  expect(spoken("system", "ko-KR")).toBe("ko");
  expect(spoken("system", "en-US")).toBe("en");
  expect(spoken("system", "fr-FR")).toBe("en");
  expect(spoken("en", "ko-KR")).toBe("en");
  expect(spoken("ko", "en-US")).toBe("ko");
});

test("a word takes the values it names and leaves the rest as written", () => {
  expect(translate("ko", "menu.editHidden", { count: 2 })).toBe(
    "메뉴 편집 · 2개 숨김",
  );
  expect(translate("en", "menu.editHidden", { count: 2 })).toBe(
    "Edit menu · 2 hidden",
  );
  expect(translate("en", "menu.moveUp", {})).toBe("Move {label} up");
});

test("what is not a language is the system's", () => {
  expect(parseLanguage("fr")).toBe("system");
  expect(parseLanguage(null)).toBe("system");
  expect(parseLanguage("ko")).toBe("ko");
});

test("the words are English until anything says otherwise", () => {
  render(
    <AccountMenu
      signedIn={false}
      compact={false}
      signIn={() => {}}
      signOut={() => {}}
    />,
  );

  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
});

test("the account's language is what the words are in", async () => {
  render(
    <LanguageProvider core={account("ko")}>
      <AccountMenu
        signedIn={false}
        compact={false}
        signIn={() => {}}
        signOut={() => {}}
      />
    </LanguageProvider>,
  );

  expect(await screen.findByRole("button", { name: "로그인" })).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBe("ko");
  expect(document.documentElement.lang).toBe("ko");
});

test("a language this PC kept is the words until the account answers, and stays when it cannot", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  const core = account("en");
  core.language.mockRejectedValue(new Error("not signed in"));
  render(
    <LanguageProvider core={core}>
      <AccountMenu
        signedIn={false}
        compact={false}
        signIn={() => {}}
        signOut={() => {}}
      />
    </LanguageProvider>,
  );

  expect(screen.getByRole("button", { name: "로그인" })).toBeDefined();
  await waitFor(() => expect(core.language).toHaveBeenCalled());
  expect(screen.getByRole("button", { name: "로그인" })).toBeDefined();
});

test("choosing a language in Look keeps it with the account and changes the words", async () => {
  const core = account("system");
  render(
    <LanguageProvider core={core}>
      <Look />
    </LanguageProvider>,
  );

  fireEvent.click(await screen.findByRole("radio", { name: "한국어" }));

  await waitFor(() =>
    expect(
      screen.getByRole("heading", { level: 1, name: "화면과 언어" }),
    ).toBeDefined(),
  );
  expect(core.setLanguage).toHaveBeenCalledWith("ko");
  expect(localStorage.getItem("garam-desktop:language")).toBe("ko");
  expect(
    (screen.getByRole("radio", { name: "한국어" }) as HTMLInputElement).checked,
  ).toBe(true);
});

test("a language the account refuses is not applied, and the person is told", async () => {
  const core = account("system");
  core.setLanguage.mockRejectedValue(new Error("offline"));
  render(
    <LanguageProvider core={core}>
      <Look />
    </LanguageProvider>,
  );

  fireEvent.click(await screen.findByRole("radio", { name: "한국어" }));

  expect((await screen.findByRole("alert")).textContent).toContain("offline");
  expect(
    screen.getByRole("heading", { level: 1, name: "Look and language" }),
  ).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBe("system");
});

test("signing out forgets the language so the next account does not inherit it", async () => {
  function Out() {
    const { forget } = useLanguage();
    return (
      <button type="button" onClick={forget}>
        forget
      </button>
    );
  }
  render(
    <LanguageProvider core={account("ko")}>
      <Out />
      <AccountMenu
        signedIn={false}
        compact={false}
        signIn={() => {}}
        signOut={() => {}}
      />
    </LanguageProvider>,
  );
  expect(await screen.findByRole("button", { name: "로그인" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "forget" }));

  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBeNull();
});
