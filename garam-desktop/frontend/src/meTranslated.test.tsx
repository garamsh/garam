import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { AiAccounts } from "./AiAccounts";
import { LanguageProvider } from "./i18n";
import { Look } from "./Look";
import { Notifications } from "./Notifications";
import { AccountsState } from "./place";
import { Settings } from "./Settings";
import { AccountsProvider } from "./SignIns";
import { stubCore } from "./stubCore";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const korean = (screen: React.ReactNode) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {screen}
    </LanguageProvider>,
  );
};

test("AI accounts keeps the PC's Claude login where the place keeps no Claude accounts", async () => {
  const core = stubCore({
    listAccounts: async (harness) =>
      harness === "codex"
        ? {
            state: AccountsState.AccountsRead,
            accounts: [
              { id: "a", label: "집", kind: "apiKey", state: "ready" },
            ],
            detail: "",
          }
        : { state: AccountsState.AccountsNone, accounts: [], detail: "" },
  });
  korean(
    <AccountsProvider core={core}>
      <AiAccounts core={core} />
    </AccountsProvider>,
  );

  await screen.findByText("집");
  expect(screen.getByText("API 키")).toBeTruthy();
  expect(screen.getByRole("region", { name: "Codex" })).toBeTruthy();
  const claude = await screen.findByRole("region", { name: "Claude" });
  expect(claude.textContent).toContain("로그인");
  // No account row and no way to add one.
  expect(screen.queryByRole("button", { name: "계정 추가" })).toBeNull();
});

test("Notifications is in Korean", async () => {
  korean(
    <Notifications
      core={{
        notifications: async () => ({
          chats: true,
          faults: true,
        }),
        setNotification: async () => ({
          chats: true,
          faults: true,
        }),
      }}
    />,
  );

  expect(await screen.findByRole("checkbox", { name: /채팅/ })).toBeTruthy();
  expect(screen.getByRole("checkbox", { name: /봇 문제/ })).toBeTruthy();
  expect(screen.getByText("알림을 받을 때")).toBeTruthy();
});

test("Look and language is in Korean", async () => {
  korean(<Look />);

  expect(screen.getByRole("heading", { name: "화면과 언어" })).toBeTruthy();
  expect(screen.getByRole("group", { name: "테마" })).toBeTruthy();
  expect(screen.getByLabelText("다크")).toBeTruthy();
  expect(screen.getByText("언어")).toBeTruthy();
});

test("the seven sections of Settings are named in Korean", () => {
  korean(
    <Settings
      core={stubCore()}
      section="profile"
      show={() => {}}
      changed={() => {}}
      account={{
        signedIn: true,
        person: { id: "grn:user:sam", name: "새봄", orgs: [] },
        signIn: () => {},
        signOut: () => {},
        rename: async () => {},
      }}
    />,
  );

  const nav = screen.getByRole("navigation", { name: "설정" });
  expect(
    within(nav)
      .getAllByRole("button")
      .map((one) => one.textContent),
  ).toEqual([
    "프로필",
    "AI 계정",
    "알림",
    "화면과 언어",
    "커넥터",
    "이 PC의 그룹",
    "고급",
  ]);
});
