import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { AiAccounts } from "../auth/AiAccounts";
import { LanguageProvider } from "../i18n";
import { Look } from "../settings/Look";
import { Notifications } from "../settings/Notifications";
import { AccountsState } from "../core/place";
import { Settings } from "../settings/Settings";
import { AccountsProvider } from "../auth/SignIns";
import { stubCore } from "../testing/stubCore";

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

  expect(await screen.findByRole("switch", { name: /채팅/ })).toBeTruthy();
  expect(screen.getByRole("switch", { name: /봇 문제/ })).toBeTruthy();
});

test("Look and language is in Korean", async () => {
  korean(<Look />);

  expect(screen.getByRole("heading", { name: "화면과 언어" })).toBeTruthy();
  expect(screen.getByRole("combobox", { name: "테마" })).toBeTruthy();
  expect(screen.getByRole("combobox", { name: "테마" }).textContent).toBe(
    "시스템",
  );
  expect(screen.getByText("언어")).toBeTruthy();
});

test("the settings' menu is named in Korean", () => {
  korean(
    <Settings
      core={stubCore()}
      section="profile"
      show={() => {}}
      changed={() => {}}
      finding={false}
      retry={() => {}}
      setFinding={() => {}}
      openPage={() => {}}
      account={{
        signedIn: true,
        person: { id: "grn:user:sam", name: "새봄", orgs: [] },
        signIn: () => {},
        signOut: () => {},
        rename: async () => {},
        openAccount: async () => {},
      }}
    />,
  );

  const nav = screen.getByRole("list", { name: "내 설정" });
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
    "자동화",
    "이 컴퓨터",
  ]);
});
