import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { LinkScreen } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { forgetHeld } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import { Paused } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";
import { InboxSeat } from "./InboxSeat";
import { SeatLinkDialog } from "./SeatLinkDialog";
import { WaitingAnswer } from "./WaitingAnswer";
import type { Core } from "../core/place";
import type { SeatView } from "../core/registeredBots";
import { stubCore } from "../testing/stubCore";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const terms = (version: number, instructions: string) => ({
  version,
  name: "Support",
  job: "Answers",
  instructions,
  hidden: false,
  at: "2026-12-20T09:00:00Z",
});

const seat = (over: Partial<SeatView>): SeatView => ({
  bringAgain: false,
  skillsWaiting: 0,
  organization: "o1",
  id: "s1",
  state: "asked" as SeatView["state"],
  terms: terms(2, "Answer the mail."),
  accepted: null,
  declined: 0,
  keeper: "",
  teams: [],
  request: {
    id: "r1",
    byOrganization: true,
    version: 2,
    at: "2026-12-21T09:00:00Z",
  },
  slug: "",
  pc: null,
  since: "0001-01-01T00:00:00Z",
  removedAt: "0001-01-01T00:00:00Z",
  bot: "",
  personal: "",
  here: false,
  paused: Paused.$zero,
  ...over,
});

const account = (id: string, kind: string) => ({
  id,
  label: "sam@example.com",
  kind,
  state: "ready",
});

// A seat's row of the Inbox opened, on a PC with a Codex subscription.
async function open(one: SeatView, over: Partial<Core> = {}) {
  const core = stubCore({
    seats: async () => [one],
    listAccounts: (async (harness: string) => ({
      state: "read",
      accounts: harness === "codex" ? [account("a1", "subscription")] : [],
      detail: "",
    })) as Core["listAccounts"],
    ...over,
  });
  answering(core);
  await screen.findByRole("button", { name: "Accept" });
}

const answering = (core: Core, newAccount?: () => void) =>
  render(
    <WaitingAnswer
      core={core}
      seats={core}
      newAccount={newAccount}
      held={{ source: "seat", id: "o1/s1" }}
      answered={() => {}}
    />,
  );

test("accepts an organization's request with the account chosen", async () => {
  const acceptSeat = vi.fn(async () => {});
  await open(seat({}), { acceptSeat });
  expect(screen.getByText("Answer the mail.")).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Accept" }));
  await screen.findByRole("dialog");
  // The risk of a Codex subscription is said, and does not stop it.
  expect(screen.getByText(/Codex subscription/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));

  await waitFor(() =>
    expect(acceptSeat).toHaveBeenCalledWith("o1", "r1", 2, {
      engine: "codex",
      account: "a1",
      model: "",
      workspaceKind: "",
      personal: "",
    }),
  );
});

test("declines a request by the version read", async () => {
  const declineSeat = vi.fn(async () => {});
  await open(seat({}), { declineSeat });
  fireEvent.click(screen.getByRole("button", { name: "Decline" }));
  await waitFor(() => expect(declineSeat).toHaveBeenCalledWith("o1", "r1", 2));
});

test("shows changed instructions before and after, and accepts them at once", async () => {
  const acceptSeatTerms = vi.fn(async () => {});
  await open(
    seat({
      state: "filled" as SeatView["state"],
      request: null,
      terms: terms(3, "Answer the calls."),
      accepted: terms(2, "Answer the mail."),
    }),
    { acceptSeatTerms },
  );
  expect(screen.getByText("Answer the mail.")).toBeDefined();
  expect(screen.getByText("Answer the calls.")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));
  await waitFor(() =>
    expect(acceptSeatTerms).toHaveBeenCalledWith("o1", "s1", 3),
  );
});

test("answers an application for a seat the person keeps", async () => {
  const refuseSeatApplication = vi.fn(async () => {});
  const applied = seat({
    organization: undefined,
    state: "applied" as SeatView["state"],
    name: "Support",
    job: "Answers",
    version: 2,
    request: {
      id: "r7",
      member: "grn:iam:acme:user/mina",
      byOrganization: false,
      version: 2,
      at: "2026-12-21T09:00:00Z",
    },
  } as Partial<SeatView>);
  const core = stubCore({
    checkPermissions: (async (_org: string, checks: object[]) =>
      checks.map((check) => ({ ...check, decision: "allow" }))) as never,
    seats: async () => [],
    orgSeats: (async () => [applied]) as never,
    members: (async () => [
      { id: "grn:iam:acme:user/mina", name: "Mina" },
    ]) as never,
    refuseSeatApplication,
  });
  render(
    <WaitingAnswer
      core={core}
      keeper={core}
      organizations={new Map([["o1", "Acme"]])}
      held={{ source: "application", id: "o1/s1" }}
      answered={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Decline" }));
  await waitFor(() =>
    expect(refuseSeatApplication).toHaveBeenCalledWith("", "o1", "r7", 2),
  );
});

const organizations = new Map([["o1", "Acme"]]);

// A garam:// address names a request (ADR-0426), which is opened where
// it is the person's and of an organization they are in.
test("opens the request an address names, and nothing for any other", async () => {
  const core = stubCore({ seats: async () => [seat({})] });
  const at = async (organization: string, request: string) => {
    const close = vi.fn();
    render(
      <SeatLinkDialog
        core={core}
        participants={async () => []}
        link={{ screen: LinkScreen.LinkSeat, organization, request }}
        organizations={organizations}
        addAccount={() => {}}
        close={close}
      />,
    );
    return close;
  };

  await at("o1", "r1");
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByText("Answer the mail.")).toBeDefined();

  for (const [organization, request] of [
    ["o1", "r9"],
    ["o2", "r1"],
  ]) {
    cleanup();
    const close = await at(organization!, request!);
    await waitFor(() => expect(close).toHaveBeenCalled());
    expect(screen.queryByRole("dialog")).toBeNull();
  }
});

test("accepts the version the window was opened on, not a later one", async () => {
  const acceptSeat = vi.fn(async () => {});
  const core = stubCore({
    listAccounts: (async () => ({
      state: "read",
      accounts: [account("a1", "key")],
      detail: "",
    })) as Core["listAccounts"],
    acceptSeat,
  });
  const drawn = (one: SeatView) => (
    <InboxSeat
      core={core}
      seat={one}
      organization="Acme"
      bots={[]}
      addAccount={() => {}}
      done={() => {}}
    />
  );
  const view = render(drawn(seat({})));
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));
  const dialog = await screen.findByRole("dialog");

  view.rerender(
    drawn(
      seat({
        terms: terms(3, "Answer the calls."),
        request: { ...seat({}).request!, version: 3 },
      }),
    ),
  );
  fireEvent.click(within(dialog).getByRole("button", { name: "Accept" }));

  await waitFor(() =>
    expect(acceptSeat).toHaveBeenCalledWith("o1", "r1", 2, expect.anything()),
  );
});

test("leads to the AI accounts from a request on a PC with none", async () => {
  const openAccounts = vi.fn();
  const core = stubCore({
    seats: async () => [seat({})],
    listAccounts: (async () => ({
      state: "read",
      accounts: [],
      detail: "",
    })) as Core["listAccounts"],
  });
  answering(core, openAccounts);
  fireEvent.click(await screen.findByRole("button", { name: "Accept" }));

  fireEvent.click(
    await screen.findByRole("button", { name: "Add an AI account" }),
  );

  expect(openAccounts).toHaveBeenCalled();
});

test("does not say a daemon too old to list accounts has none", async () => {
  await open(seat({}), {
    listAccounts: (async () => ({
      state: "daemonOlder",
      accounts: [],
      detail: "the daemon is older",
    })) as Core["listAccounts"],
  });
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "the daemon is older",
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});
