import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { HELP, HelpLink, HelpProvider, helpUrl } from "./help";
import { LanguageProvider } from "../i18n";
import { stubCore } from "../testing/stubCore";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// The page answers to these anchors: one that moves here breaks a link.
test("names the places of the help page", () => {
  expect(HELP).toEqual({
    signIn: "ai-sign-in",
    signInCode: "ai-sign-in-code",
    botStuck: "bot-stuck",
    contact: "contact",
  });
});

test("addresses the page by language and place, and by nothing else", () => {
  const web = "https://garam.sh";
  expect(helpUrl(web, false)).toBe("https://garam.sh/help");
  expect(helpUrl(web, true)).toBe("https://garam.sh/help/ko");
  expect(helpUrl(web, true, HELP.botStuck)).toBe(
    "https://garam.sh/help/ko#bot-stuck",
  );
});

test.each([
  ["en", "Get help", "https://garam.sh/help#contact"],
  ["ko", "도움말 보기", "https://garam.sh/help/ko#contact"],
])("opens the page of the app's language: %s", async (said, name, url) => {
  const openLink = vi.fn();
  const core = stubCore({
    language: async () => said,
    web: async () => "https://garam.sh",
    openLink,
  });
  render(
    <LanguageProvider core={core}>
      <HelpProvider core={core}>
        <HelpLink place={HELP.contact} />
      </HelpProvider>
    </LanguageProvider>,
  );

  fireEvent.click(await screen.findByRole("button", { name }));

  await vi.waitFor(() => expect(openLink).toHaveBeenCalledWith(url));
});
