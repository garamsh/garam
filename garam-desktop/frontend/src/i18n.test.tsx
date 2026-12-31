import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { useEffect } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { AccountMenu } from "./auth/AccountMenu";
import {
  type Language,
  LanguageProvider,
  localeOf,
  parseLanguage,
  spoken,
  translate,
  useLanguage,
} from "./i18n";
import { Look } from "./settings/Look";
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

// What the select's list asks of jsdom, which it does not have.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

// Opens a setting's select and picks one of its choices.
async function choose(select: string | RegExp, choice: string) {
  fireEvent.keyDown(await screen.findByRole("combobox", { name: select }), {
    key: "ArrowDown",
  });
  fireEvent.click(await screen.findByRole("option", { name: choice }));
}

test("Korean says every word English does", () => {
  expect(Object.keys(ko).sort()).toEqual(Object.keys(en).sort());
  for (const [word, text] of Object.entries(ko)) {
    // A particle follows the word before it, which English has none of.
    const holes = (s: string) =>
      (s.match(/\{\w+\}/g) ?? [])
        .filter((hole) => !["{ga}", "{eul}", "{wa}", "{topic}"].includes(hole))
        .sort();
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
  expect(translate("ko", "here.leaveMembership", { name: "채팅" })).toBe(
    "채팅에서 탈퇴",
  );
  expect(translate("en", "here.leaveMembership", { name: "Chat" })).toBe(
    "Leave Chat",
  );
  expect(translate("en", "shell.switchOrg", {})).toBe(
    "{name}, switch organization",
  );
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
      signIn={() => {}}
      signOut={() => {}}
      store={() => {}}
    />,
  );

  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
});

test("the account's language is what the words are in", async () => {
  render(
    <LanguageProvider core={account("ko")}>
      <AccountMenu
        signedIn={false}
        signIn={() => {}}
        signOut={() => {}}
        store={() => {}}
      />
    </LanguageProvider>,
  );

  expect(await screen.findByRole("button", { name: "로그인" })).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBe("ko");
  // The provider sets `lang` in a passive effect, flushed after the
  // commit `findByRole` observes; wait on what is asserted.
  await waitFor(() => expect(document.documentElement.lang).toBe("ko"));
});

test("a language this PC kept is the words until the account answers, and stays when it cannot", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  const core = account("en");
  core.language.mockRejectedValue(new Error("not signed in"));
  render(
    <LanguageProvider core={core}>
      <AccountMenu
        signedIn={false}
        signIn={() => {}}
        signOut={() => {}}
        store={() => {}}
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

  await choose(/Language|언어/, "한국어");

  await waitFor(() =>
    expect(
      screen.getByRole("heading", { level: 1, name: "화면과 언어" }),
    ).toBeDefined(),
  );
  expect(core.setLanguage).toHaveBeenCalledWith("ko");
  expect(localStorage.getItem("garam-desktop:language")).toBe("ko");
  expect(screen.getByRole("combobox", { name: "언어" }).textContent).toBe(
    "한국어",
  );
});

test("a language the account refuses is not applied, and the person is told", async () => {
  const core = account("system");
  core.setLanguage.mockRejectedValue(new Error("offline"));
  render(
    <LanguageProvider core={core}>
      <Look />
    </LanguageProvider>,
  );

  await choose(/Language|언어/, "한국어");

  expect((await screen.findByRole("alert")).textContent).toContain("offline");
  expect(
    screen.getByRole("heading", { level: 1, name: "Look and language" }),
  ).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBe("system");
});

// With no account signed in there is none to keep the language with,
// so it is kept on this PC; the refusing account above is the control.
test("a signed-out person's language is kept on this PC and applied", async () => {
  const core = account("system");
  core.setLanguage.mockRejectedValue(new Error("not signed in"));
  render(
    <LanguageProvider core={core}>
      <Look signedIn={false} />
    </LanguageProvider>,
  );

  await choose("Language", "한국어");

  await waitFor(() =>
    expect(
      screen.getByRole("heading", { level: 1, name: "화면과 언어" }),
    ).toBeDefined(),
  );
  expect(core.setLanguage).not.toHaveBeenCalled();
  expect(localStorage.getItem("garam-desktop:language-here")).toBe("ko");
  expect(screen.queryByRole("alert")).toBeNull();
});

function SignedOut() {
  const { forget } = useLanguage();
  useEffect(forget, [forget]);
  return <Look signedIn={false} />;
}

test("a language chosen with no account signed in is there when the app opens again", async () => {
  const core = account("system");
  core.language.mockRejectedValue(new Error("not signed in"));
  const open = () =>
    render(
      <LanguageProvider core={core}>
        <SignedOut />
      </LanguageProvider>,
    );
  open();
  await choose(/Language|언어/, "한국어");
  await screen.findByRole("heading", { level: 1, name: "화면과 언어" });
  cleanup();

  open();

  expect(
    screen.getByRole("heading", { level: 1, name: "화면과 언어" }),
  ).toBeDefined();
});

test("signing out leaves this PC's own language and none of the account's", async () => {
  localStorage.setItem("garam-desktop:language-here", "ko");
  localStorage.setItem("garam-desktop:language", "en");
  const core = account("en");
  core.language.mockRejectedValue(new Error("not signed in"));
  render(
    <LanguageProvider core={core}>
      <SignedOut />
    </LanguageProvider>,
  );

  expect(
    await screen.findByRole("heading", { level: 1, name: "화면과 언어" }),
  ).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBeNull();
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
        signIn={() => {}}
        signOut={() => {}}
        store={() => {}}
      />
    </LanguageProvider>,
  );
  expect(await screen.findByRole("button", { name: "로그인" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "forget" }));

  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
  expect(localStorage.getItem("garam-desktop:language")).toBeNull();
});

test.each([
  ["en", "en-US", "9:46 AM"],
  ["en", "en-GB", "9:46"],
  ["ko", "ko-KR", "오전 9:46"],
  // The words decide the language and the computer only the region.
  ["en", "ko-KR", "9:46 AM"],
  // A computer set to no language leaves the words' own.
  ["en", "C.UTF-8", "9:46 AM"],
] as const)(
  "tells the time in %s words on a %s computer",
  (words, os, said) => {
    const at = new Date(2026, 0, 1, 9, 46);
    const time = at.toLocaleTimeString(localeOf(words, os), {
      hour: "numeric",
      minute: "2-digit",
    });
    expect(time.replace(/\s/g, " ")).toBe(said);
  },
);
