import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { AiAccounts } from "./AiAccounts";
import type { Clouds } from "./accounts";
import { ClaudeLogin } from "./ClaudeLogin";
import { CloudComing } from "./CloudComing";
import { LanguageProvider } from "../i18n";
import {
  AccountsState,
  type CloudAccount,
  type EngineAccount,
  type LoginAnswer,
} from "../core/place";
import { AccountsProvider } from "./SignIns";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const REGISTERED =
  "Switching also moves bots registered to organization seats to this resource.";

const NAME = "Microsoft Foundry · team-east";
const cloud = (over: Partial<CloudAccount> = {}): CloudAccount => ({
  id: "foundry",
  where: "team-east",
  inUse: false,
  gone: false,
  canUse: true,
  ...over,
});
const login = (over: Partial<EngineAccount> = {}) =>
  ({
    id: "default",
    label: "ada@example.com",
    state: "ready",
    inUse: true,
    ...over,
  }) as EngineAccount;

async function show(
  first: CloudAccount[],
  accounts = [login()],
  coming: string[] = [],
) {
  let now = first;
  const clouds = {
    list: vi.fn(async () => now),
    use: vi.fn(async () => (now = [cloud({ inUse: true })])),
    leave: vi.fn(async () => (now = [cloud()])),
    coming: vi.fn(async () => coming),
  } satisfies Clouds;
  const use = vi.fn(async () => read(accounts));
  const core = stubCore({
    listAccounts: async (harness: string) =>
      harness === "claude-code"
        ? read(accounts)
        : { state: AccountsState.AccountsNone, accounts: [], detail: "" },
    accountSwitching: {
      use,
      auto: async () => undefined,
      setAuto: async () => {},
      settle: async () => {},
    },
    clouds,
  });
  render(
    <AccountsProvider core={core}>
      <AiAccounts core={core} />
    </AccountsProvider>,
  );
  await act(async () => {});
  return { clouds, use };
}
const read = (accounts: EngineAccount[]) => ({
  state: AccountsState.AccountsRead,
  accounts,
  detail: "",
});
const press = async (of: HTMLElement, name: string) => {
  fireEvent.click(within(of).getByRole("button", { name }));
  await act(async () => {});
};
const row = () => screen.getByRole("group", { name: NAME });
const account = () =>
  screen.getByText("ada@example.com").closest<HTMLElement>("li")!;

it("shows no cloud where the settings name none", async () => {
  await show([]);
  expect(screen.queryByRole("group", { name: NAME })).toBeNull();
});

it("offers no switch to a cloud where the daemon is too old for it", async () => {
  await show([cloud({ canUse: false })]);
  expect(within(row()).queryByRole("button")).toBeNull();
});

it("leaves a cloud in use whatever the daemon is", async () => {
  const { clouds } = await show([cloud({ inUse: true, canUse: false })]);
  await press(row(), "Stop using");
  expect(clouds.leave).toHaveBeenCalledOnce();
});

it("puts the bots on the cloud and back on a login as the person says", async () => {
  const { clouds, use } = await show([cloud()]);
  expect(within(row()).getByText("API key")).toBeTruthy();
  expect(within(row()).queryByText("In use")).toBeNull();
  expect(clouds.use).not.toHaveBeenCalled();

  expect(within(row()).getByText(REGISTERED)).toBeTruthy();
  await press(row(), "Switch");
  expect(clouds.use).toHaveBeenCalledOnce();
  expect(within(row()).queryByText(REGISTERED)).toBeNull();
  expect(within(row()).getByText("In use")).toBeTruthy();
  expect(within(account()).queryByText("In use")).toBeNull();

  await press(account(), "Switch");
  expect(clouds.leave).toHaveBeenCalledOnce();
  expect(use).not.toHaveBeenCalled();
  expect(within(account()).getByText("In use")).toBeTruthy();
});

it("shows the cloud beside no login at all, and leaves it", async () => {
  const { clouds } = await show(
    [cloud({ inUse: true, gone: true })],
    [login({ state: "missing", inUse: undefined })],
  );
  expect(
    within(row()).getByText(/settings do not name this resource/),
  ).toBeTruthy();
  await press(row(), "Stop using");
  expect(clouds.leave).toHaveBeenCalledOnce();
});

it("chooses the login the person switches to before it leaves the cloud", async () => {
  const { clouds, use } = await show(
    [cloud({ inUse: true })],
    [
      login({ inUse: undefined }),
      login({ id: "two", label: "bob@example.com" }),
    ],
  );
  await press(account(), "Switch");
  expect(use).toHaveBeenCalledWith("claude-code", "default");
  expect(clouds.leave).toHaveBeenCalledOnce();
  expect(use.mock.invocationCallOrder[0]).toBeLessThan(
    clouds.leave.mock.invocationCallOrder[0],
  );
});

it.each([
  ["bedrock", /Amazon Bedrock\. Bots cannot use it yet/],
  ["vertex", /Google Vertex AI\. Bots cannot use it yet/],
])(
  "says that no bot runs on %s yet, whether or not there is a login",
  async (id, words) => {
    await show([], [login()], [id]);
    expect(screen.getByText(words)).toBeTruthy();
    cleanup();
    await show([], [login({ state: "missing", inUse: undefined })], [id]);
    expect(screen.getByText(words)).toBeTruthy();
    cleanup();
    await show([]);
    expect(screen.queryByText(/cannot use it yet/)).toBeNull();
  },
);

it("says so where the first bot asks for a login", async () => {
  render(
    <ClaudeLogin
      core={stubCore({
        login: async () =>
          ({ state: "read", login: { state: "missing" } }) as LoginAnswer,
        clouds: {
          coming: async () => ["bedrock"],
        } as Partial<Clouds> as Clouds,
      })}
      choose={() => {}}
    />,
  );
  expect(await screen.findByText(/Amazon Bedrock\. Bots cannot/)).toBeTruthy();
});

it.each([
  ["bedrock", /Amazon Bedrock을 씁니다/],
  ["vertex", /Google Vertex AI를 씁니다/],
])("reads in Korean with the particle of %s", async (id, words) => {
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <CloudComing
        core={stubCore({
          clouds: { coming: async () => [id] } as Partial<Clouds> as Clouds,
        })}
      />
    </LanguageProvider>,
  );
  expect(await screen.findByText(words)).toBeTruthy();
});
