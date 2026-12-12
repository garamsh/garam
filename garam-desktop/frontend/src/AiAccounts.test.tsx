import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { AiAccounts } from "./AiAccounts";
import {
  type AccountsAnswer,
  AccountsState,
  type EngineAccount,
} from "./place";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const account = (over: Partial<EngineAccount>): EngineAccount => ({
  id: "default",
  label: "Owner",
  kind: "subscription",
  state: "ready",
  ...over,
});
const read = (accounts: EngineAccount[]): AccountsAnswer => ({
  state: AccountsState.AccountsRead,
  accounts,
  detail: "",
});

// A core whose codex has these accounts and opencode has none.
function core(accounts: EngineAccount[], over = {}) {
  return stubCore({
    engines: async () => [
      { id: "codex", name: "Codex" } as never,
      { id: "opencode", name: "OpenCode" } as never,
    ],
    listAccounts: async (harness) =>
      harness === "codex"
        ? read(accounts)
        : { state: AccountsState.AccountsNone, accounts: [], detail: "" },
    ...over,
  });
}

test("lists an engine's accounts with their states and shows a resting one's time", async () => {
  const restUntil = new Date(2030, 0, 1, 15, 4).toISOString();
  render(
    <AiAccounts
      core={core([
        account({}),
        account({ id: "b", label: "Work", state: "resting", restUntil }),
        account({ id: "c", label: "Old", state: "expired", kind: "apiKey" }),
      ])}
    />,
  );

  expect(await screen.findByText("Codex")).toBeDefined();
  expect(screen.getByText("Work")).toBeDefined();
  expect(screen.getByText(/Resting, resumes 15:04/)).toBeDefined();
  expect(screen.getByText(/API key · Expired: sign in with/)).toBeDefined();
  expect(screen.queryByText("OpenCode")).toBeNull();
});

test("moves an account down by sending the whole order", async () => {
  const orderAccounts = vi.fn(async () =>
    read([account({ id: "b", label: "Work" }), account({})]),
  );
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        orderAccounts,
      })}
    />,
  );

  await screen.findByText("Work");
  fireEvent.click(screen.getAllByRole("button", { name: "Move down" })[0]);

  await waitFor(() =>
    expect(orderAccounts).toHaveBeenCalledWith("codex", ["b", "default"]),
  );
  await waitFor(() =>
    expect(screen.getAllByRole("listitem")[0].textContent).toContain("Work"),
  );
});

test("renames an account", async () => {
  const renameAccount = vi.fn(async () => read([account({ label: "Mine" })]));
  render(<AiAccounts core={core([account({})], { renameAccount })} />);

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Rename" }));
  fireEvent.change(screen.getByLabelText("Account name"), {
    target: { value: "Mine" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(renameAccount).toHaveBeenCalledWith("codex", "default", "Mine"),
  );
  expect(await screen.findByText("Mine")).toBeDefined();
});

test("removes an account other than the default one after a second click", async () => {
  const removeAccount = vi.fn(async () => read([account({})]));
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        removeAccount,
      })}
    />,
  );

  await screen.findByText("Work");
  // The engine's own login has no remove button.
  expect(screen.getAllByRole("button", { name: "Remove" })).toHaveLength(1);
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  expect(removeAccount).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Remove for good" }));

  await waitFor(() => expect(removeAccount).toHaveBeenCalledWith("codex", "b"));
  await waitFor(() => expect(screen.queryByText("Work")).toBeNull());
});

test("the remove confirmation says Bots move on, and can be cancelled", async () => {
  const removeAccount = vi.fn();
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        removeAccount,
      })}
    />,
  );

  await screen.findByText("Work");
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  expect(screen.getByText(/moves on to the next one/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  expect(screen.queryByText(/moves on to the next one/)).toBeNull();
  expect(removeAccount).not.toHaveBeenCalled();
});

test("a refused rename keeps the form open and shows why", async () => {
  const renameAccount = vi.fn(async () => {
    throw new Error("a label is one line");
  });
  render(<AiAccounts core={core([account({})], { renameAccount })} />);

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Rename" }));
  fireEvent.change(screen.getByLabelText("Account name"), {
    target: { value: "Mine" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(
    (await screen.findAllByText(/a label is one line/)).length,
  ).toBeGreaterThan(0);
  expect(screen.getByLabelText("Account name")).toBeDefined();
});

test("a second reorder waits for the first one's answer", async () => {
  let answer: (list: AccountsAnswer) => void = () => {};
  const orderAccounts = vi.fn(
    () => new Promise<AccountsAnswer>((resolve) => (answer = resolve)),
  );
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        orderAccounts,
      })}
    />,
  );

  await screen.findByText("Work");
  fireEvent.click(screen.getAllByRole("button", { name: "Move down" })[0]);

  await waitFor(() =>
    expect(
      screen
        .getAllByRole("button", { name: /Move (up|down)/ })
        .every((b) => (b as HTMLButtonElement).disabled),
    ).toBe(true),
  );
  answer(read([account({ id: "b", label: "Work" }), account({})]));
  await waitFor(() =>
    expect(
      (
        screen.getAllByRole("button", {
          name: "Move down",
        })[0] as HTMLButtonElement
      ).disabled,
    ).toBe(false),
  );
  expect(orderAccounts).toHaveBeenCalledTimes(1);
});
