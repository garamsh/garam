import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { AccountsContext, useAccounts } from "../auth/accounts";
import { AccountSetting } from "./AccountSetting";
import type { AccountsAnswer, Bot, Core, EngineAccount } from "../core/place";

afterEach(cleanup);

const first: EngineAccount = {
  id: "default",
  label: "sam@example.com",
  kind: "subscription",
  state: "ready",
};
const second: EngineAccount = {
  ...first,
  id: "b",
  label: "team@example.com",
  inUse: true,
};

function WithAccounts({
  accounts,
  children,
}: {
  accounts: EngineAccount[];
  children: React.ReactNode;
}) {
  const none = useAccounts();
  const answer = { state: "read", accounts, detail: "" } as AccountsAnswer;
  return (
    <AccountsContext
      value={{ ...none, engines: { "claude-code": { answer } } }}
    >
      {children}
    </AccountsContext>
  );
}

async function show(
  accounts: EngineAccount[],
  own: string[],
  follow = vi.fn(async () => {}),
) {
  const core = {
    readBot: async () => ({
      name: "mira",
      owner: "cluster",
      origin: Origin.OriginAPI,
      settings: { definition: { harness: "claude-code" } },
      accounts: own,
    }),
    accountSwitching: {
      auto: async () => ({ claude: true, codex: false }),
      setAuto: vi.fn(),
      settle: vi.fn(),
      follow,
    },
  } as unknown as Core;
  render(
    <WithAccounts accounts={accounts}>
      <AccountSetting core={core} bot={{ name: "mira" } as Bot} />
    </WithAccounts>,
  );
  await act(async () => {});
  return follow;
}

test("a bot kept to another account says so and can follow the one in use", async () => {
  const follow = await show(
    [{ ...first, bots: ["mira"] }, second],
    ["default"],
  );

  expect(screen.getByText("sam@example.com")).toBeDefined();
  expect(screen.getByText("This bot stays on this account")).toBeDefined();
  fireEvent.click(
    screen.getByRole("button", { name: "Follow the account in use" }),
  );
  await act(async () => {});
  expect(follow).toHaveBeenCalledWith("mira");
  expect(screen.queryByRole("button")).toBeNull();
});

test("a change that failed keeps the button and says so", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  await show(
    [{ ...first, bots: ["mira"] }, second],
    ["default"],
    vi.fn(async () => {
      throw new Error("the daemon is gone");
    }),
  );

  fireEvent.click(screen.getByRole("button"));
  await act(async () => {});
  expect(screen.getByRole("alert")).toBeDefined();
  expect(
    screen.getByRole("button", { name: "Follow the account in use" }),
  ).toBeDefined();
});

test("a bot whose own list has the account in use follows it already", async () => {
  await show([first, { ...second, bots: ["mira"] }], ["default", "b"]);

  expect(screen.getByText("team@example.com")).toBeDefined();
  expect(screen.queryByRole("button")).toBeNull();
});

test("one account alone needs no row", async () => {
  await show([{ ...first, inUse: true, bots: ["mira"] }], []);

  expect(screen.queryByText("AI account")).toBeNull();
});

test("a bot kept to accounts that were removed says so and can follow the one in use", async () => {
  // One account is left, and the bot runs on none.
  const follow = await show([second], ["gone"]);

  expect(
    screen.getByText("The account set for this bot was removed"),
  ).toBeDefined();
  fireEvent.click(
    screen.getByRole("button", { name: "Follow the account in use" }),
  );
  await act(async () => {});
  expect(follow).toHaveBeenCalledWith("mira");
});

test("a bot kept to several accounts is not said to stay on one", async () => {
  const third = { ...first, id: "c", label: "spare@example.com" };
  await show([{ ...first, bots: ["mira"] }, second, third], ["default", "c"]);

  expect(
    screen.getByText("This bot stays on the accounts set for it"),
  ).toBeDefined();
  expect(screen.queryByText("This bot stays on this account")).toBeNull();
});

test("a bot whose list has an account by its earlier name is not said to have lost it", async () => {
  await show([{ ...first, inUse: true, bots: ["mira"] }], ["earlier-name"]);
  expect(screen.queryByText("AI account")).toBeNull();
  cleanup();

  await show([{ ...first, bots: ["mira"] }, second], ["earlier-name"]);
  expect(
    screen.queryByText("The account set for this bot was removed"),
  ).toBeNull();
  expect(screen.getByText("This bot stays on this account")).toBeDefined();
  expect(
    screen.getByRole("button", { name: "Follow the account in use" }),
  ).toBeDefined();
});
