import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { AiAccounts } from "./AiAccounts";
import { LanguageProvider } from "./i18n";
import { Look } from "./Look";
import { Notifications } from "./Notifications";
import { AccountsState } from "./place";
import { Settings } from "./Settings";
import { stubCore } from "./stubCore";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

// An engine as the core describes it, with the command that signs it in.
const engine = (id: string, name: string) =>
  ({ id, name, signIn: { command: `${id} login` } }) as never;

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

test("AI accounts says the order they are used in, in Korean", async () => {
  const account = (id: string, label: string) => ({
    id,
    label,
    kind: "subscription",
    state: "ready",
  });
  korean(
    <AiAccounts
      core={stubCore({
        engines: async () => [engine("claude-code", "Claude")],
        listAccounts: async (harness) =>
          harness !== "claude-code"
            ? { state: AccountsState.AccountsNone, accounts: [], detail: "" }
            : {
                state: AccountsState.AccountsRead,
                accounts: [account("a", "집"), account("b", "회사")],
                detail: "",
              },
      })}
    />,
  );

  expect(
    await screen.findByText(
      "위에서부터 차례로 쓰고, 하나를 다 쓰면 다음 계정으로 넘어갑니다.",
    ),
  ).toBeTruthy();
  expect(screen.getAllByText("구독 · 사용 가능")).toHaveLength(2);
  expect(screen.getAllByRole("button", { name: "이름 바꾸기" })).toHaveLength(
    2,
  );
});

test("one AI account has no order to explain", async () => {
  korean(
    <AiAccounts
      core={stubCore({
        engines: async () => [engine("claude-code", "Claude")],
        listAccounts: async (harness) =>
          harness !== "claude-code"
            ? { state: AccountsState.AccountsNone, accounts: [], detail: "" }
            : {
                state: AccountsState.AccountsRead,
                accounts: [
                  {
                    id: "a",
                    label: "집",
                    kind: "subscription",
                    state: "ready",
                  },
                ],
                detail: "",
              },
      })}
    />,
  );

  await screen.findByText("집");
  expect(screen.queryByText(/차례로 쓰고/)).toBeNull();
});

test("a place that keeps no Claude accounts shows no Claude section", async () => {
  const none = { state: AccountsState.AccountsNone, accounts: [], detail: "" };
  korean(
    <AiAccounts
      core={stubCore({
        engines: async () => [
          engine("claude-code", "Claude"),
          engine("codex", "Codex"),
        ],
        listAccounts: async (harness) =>
          harness === "codex"
            ? {
                state: AccountsState.AccountsRead,
                accounts: [
                  {
                    id: "a",
                    label: "집",
                    kind: "subscription",
                    state: "ready",
                  },
                ],
                detail: "",
              }
            : none,
      })}
    />,
  );

  await screen.findByText("집");
  expect(screen.getByRole("region", { name: "Codex" })).toBeTruthy();
  expect(screen.queryByRole("region", { name: "Claude" })).toBeNull();
});

test("Notifications is in Korean", async () => {
  korean(
    <Notifications
      core={{
        notifications: async () => ({
          chats: true,
          handOffs: false,
          faults: true,
        }),
        setNotification: async () => ({
          chats: true,
          handOffs: false,
          faults: true,
        }),
      }}
    />,
  );

  expect(await screen.findByRole("checkbox", { name: /채팅/ })).toBeTruthy();
  expect(screen.getByRole("checkbox", { name: /넘겨받은 일/ })).toBeTruthy();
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

test("the Me group of Settings is named and marked in Korean", () => {
  korean(
    <Settings
      core={stubCore()}
      section="profile"
      show={() => {}}
      changed={() => {}}
      account={{
        signedIn: true,
        person: { name: "새봄", orgs: [] },
        signIn: () => {},
        signOut: () => {},
        rename: async () => {},
      }}
    />,
  );

  const me = screen.getByRole("group", { name: "나" });
  expect(me.textContent).toContain("새");
  for (const name of ["프로필", "AI 계정", "알림", "화면과 언어"]) {
    expect(screen.getAllByRole("button", { name }).length).toBeGreaterThan(0);
  }
});
