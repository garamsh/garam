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
import {
  AccountsState,
  type CloudAccount,
  type EngineAccount,
} from "../core/place";
import { AccountsProvider } from "./SignIns";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const REGISTERED =
  "Switching also moves bots registered to organization seats to this cloud.";

const NAME = "Microsoft Foundry · team-east";
const cloud = (over: Partial<CloudAccount> = {}): CloudAccount => ({
  id: "foundry",
  where: "team-east",
  inUse: false,
  gone: false,
  canUse: true,
  next: "",
  unusable: "",
  setting: "",
  signIn: false,
  refresh: false,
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

async function show(first: CloudAccount[], accounts = [login()]) {
  let now = first;
  const clouds = {
    list: vi.fn(async () => now),
    use: vi.fn(async () => (now = [cloud({ inUse: true })])),
    leave: vi.fn(async () => (now = [cloud()])),
    signIn: vi.fn(async () => (now = [{ ...now[0], signIn: false }])),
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
    within(row()).getByText(/settings do not name this cloud/),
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

const EVERY = /every model this cloud account can/;
const named = (name: string) => screen.getByRole("group", { name });

it("has the person sign in again by the command their settings name", async () => {
  const vertex = { id: "vertex", where: "our-project · global", inUse: true };
  const { clouds } = await show([
    cloud({ ...vertex, signIn: true, refresh: true }),
  ]);
  const row = () => named("Google Vertex AI · our-project · global");
  expect(within(row()).getByText(/signed out of this cloud/)).toBeTruthy();
  expect(within(row()).getByText(EVERY)).toBeTruthy();
  expect(within(row()).queryByText("API key")).toBeNull();
  expect(clouds.signIn).not.toHaveBeenCalled();

  await press(row(), "Sign in again");
  expect(clouds.signIn).toHaveBeenCalledOnce();
  expect(within(row()).queryByText(/signed out/)).toBeNull();
});

it("says to sign in where a switch finds the person signed out", async () => {
  const bedrock = { id: "bedrock", where: "default · eu-west-1" };
  const { clouds } = await show([cloud(bedrock)]);
  clouds.use.mockRejectedValueOnce(
    new Error("signed out", { cause: { code: "cloud.sign_in" } }),
  );
  const row = () => named("Amazon Bedrock · default · eu-west-1");
  await press(row(), "Switch");
  expect(within(row()).getByText(/with its own tool/)).toBeTruthy();
  expect(
    within(row()).queryByRole("button", { name: "Sign in again" }),
  ).toBeNull();
  expect(within(row()).queryByText("In use")).toBeNull();
});

it("says why a cloud cannot be used, and offers no switch to it", async () => {
  await show([
    cloud({
      id: "bedrock",
      where: "us-east-1",
      canUse: false,
      unusable: "credentials",
      setting: "AWS_ACCESS_KEY_ID",
    }),
  ]);
  const row = named("Amazon Bedrock · us-east-1");
  expect(
    within(row).getByText(/Cannot be used: AWS_ACCESS_KEY_ID names/),
  ).toBeTruthy();
  expect(within(row).queryByRole("button")).toBeNull();
});

it("moves to what the settings name now by a press alone", async () => {
  const { clouds } = await show([
    cloud({
      id: "bedrock",
      where: "old · us-east-1",
      inUse: true,
      gone: true,
      next: "new · us-east-1",
    }),
  ]);
  const row = named("Amazon Bedrock · old · us-east-1");
  expect(within(row).getByText(/now name new · us-east-1/)).toBeTruthy();
  expect(within(row).getByRole("button", { name: "Stop using" })).toBeTruthy();
  expect(clouds.use).not.toHaveBeenCalled();
  await press(row, "Switch");
  expect(clouds.use).toHaveBeenCalledOnce();
});
