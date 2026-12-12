import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { OrgBots } from "./OrgBots";
import type { Bot } from "./place";
import { RegistrationState } from "./registeredBots";
import { stubCore } from "./stubCore";
import { botRequestOf, registrationOf } from "./stubRegisteredBots";

afterEach(cleanup);

const org = { id: "o1", name: "Acme" };

const own = (name: string) => ({ name }) as Bot;

const withBots = (names: string[]) => ({
  listBots: async () => ({
    state: "read" as never,
    bots: names.map(own),
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  readBot: async () =>
    ({ settings: { definition: { soul: "Paint." } } }) as never,
});

test("lists the active bots and the ones waiting, of this organization alone", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Painter",
        state: RegistrationState.StateActive,
        bot: "painter",
      }),
      registrationOf({ id: "b", name: "Scribe" }),
      registrationOf({ id: "c", name: "Other", organization: "o2" }),
    ],
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  expect(await screen.findByText("Waiting to join")).toBeTruthy();
  expect(screen.getByText("Acme bots")).toBeTruthy();
  expect(screen.getAllByText("Scribe").length).toBeGreaterThan(0);
  expect(screen.queryByText("Other")).toBeNull();
});

test("opens the active bot and ends its registration after asking", async () => {
  const endRegistered = vi.fn(async () => {});
  const openBot = vi.fn();
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Painter",
        state: RegistrationState.StateActive,
        bot: "painter",
      }),
    ],
    endRegistered,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={openBot}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Open the bot" }));
  expect(openBot).toHaveBeenCalledWith("painter");
  fireEvent.click(screen.getByRole("button", { name: "End registration" }));
  expect(endRegistered).not.toHaveBeenCalled();
  expect(
    screen.getByText(/The bot you offered it from is not touched/),
  ).toBeTruthy();
  fireEvent.click(
    screen.getAllByRole("button", { name: "End registration" }).at(-1)!,
  );
  await waitFor(() => expect(endRegistered).toHaveBeenCalledWith("a"));
});

test("offers a bot with its name and SOUL", async () => {
  const offerBot = vi.fn(async (organization: string, name: string) =>
    registrationOf({ organization, name }),
  );
  const core = stubCore({ ...withBots(["mira"]), offerBot });
  render(
    <OrgBots
      core={core}
      org={org}
      offering
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  await screen.findByRole("option", { name: "mira" });
  fireEvent.click(screen.getByRole("button", { name: "Offer" }));
  await waitFor(() =>
    expect(offerBot).toHaveBeenCalledWith("o1", "mira", "Paint.", ""),
  );
});

test("answers an invitation with one of the owner's bots, or declines it", async () => {
  const answerInvitation = vi.fn(async (id: string, name: string) =>
    registrationOf({ id, name }),
  );
  const endRegistered = vi.fn(async () => {});
  const core = stubCore({
    ...withBots(["mira"]),
    registrations: async () => [
      registrationOf({
        id: "i1",
        name: "Painter",
        state: RegistrationState.StateInvited,
      }),
    ],
    answerInvitation,
    endRegistered,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  // The bots of this PC are read before the answer can be sent.
  await screen.findByRole("option", { name: "mira" });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() =>
    expect(answerInvitation).toHaveBeenCalledWith(
      "i1",
      "Painter",
      "Paint.",
      "",
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "Decline" }));
  await waitFor(() => expect(endRegistered).toHaveBeenCalledWith("i1"));
});

test("shows the bot an organization asked for with its SOUL, and accepts or refuses it", async () => {
  const acceptBotRequest = vi.fn(async (id: string) =>
    botRequestOf({ id, state: "accepted" }),
  );
  const refuseBotRequest = vi.fn(async (id: string) =>
    botRequestOf({ id, state: "refused" }),
  );
  const core = stubCore({
    botRequests: async () => [
      botRequestOf({ id: "q1", name: "Painter", soul: "Paint walls." }),
      botRequestOf({ id: "q2", name: "Elsewhere", organization: "o2" }),
    ],
    acceptBotRequest,
    refuseBotRequest,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /Painter/ }));
  expect(screen.getByText("Paint walls.")).toBeTruthy();
  expect(screen.queryByText("Elsewhere")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));
  await waitFor(() => expect(acceptBotRequest).toHaveBeenCalledWith("q1"));
  expect(await screen.findByRole("status")).toBeTruthy();
  fireEvent.click(await screen.findByRole("button", { name: /Painter/ }));
  fireEvent.click(screen.getByRole("button", { name: "Refuse" }));
  await waitFor(() => expect(refuseBotRequest).toHaveBeenCalledWith("q1"));
});

test("offers a bot into the workspace kind the person chose", async () => {
  const offerBot = vi.fn(async (organization: string, name: string) =>
    registrationOf({ organization, name }),
  );
  const core = stubCore({
    ...withBots(["mira"]),
    offerBot,
    workspaceKinds: async () => [
      { kind: "host_sandbox", ready: true, message: "" },
      { kind: "mvmd", ready: true, message: "" },
    ],
  } as never);
  render(
    <OrgBots
      core={core}
      org={org}
      offering
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  await screen.findByRole("option", { name: "mira" });
  fireEvent.change(screen.getByLabelText("Where it works"), {
    target: { value: "mvmd" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Offer" }));
  await waitFor(() =>
    expect(offerBot).toHaveBeenCalledWith("o1", "mira", "Paint.", "mvmd"),
  );
});

test("answers an invitation into the workspace kind the person chose", async () => {
  const answerInvitation = vi.fn(async (id: string, name: string) =>
    registrationOf({ id, name }),
  );
  const core = stubCore({
    ...withBots(["mira"]),
    registrations: async () => [
      registrationOf({
        id: "i1",
        name: "Painter",
        state: RegistrationState.StateInvited,
      }),
    ],
    answerInvitation,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  await screen.findByRole("option", { name: "mira" });
  fireEvent.change(screen.getByLabelText("Where it works"), {
    target: { value: "container" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() =>
    expect(answerInvitation).toHaveBeenCalledWith(
      "i1",
      "Painter",
      "Paint.",
      "container",
    ),
  );
});

test("shows the bot an organization ended no more, and says when the registrations could not be read", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "e",
        name: "Gone",
        state: RegistrationState.StateEnded,
      }),
    ],
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  expect((await screen.findAllByText("No bots yet.")).length).toBeGreaterThan(
    0,
  );
  expect(screen.queryByText("Gone")).toBeNull();
});

test("says so when the registrations could not be read", async () => {
  const core = stubCore({
    registrations: async () => {
      throw new Error("refused");
    },
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  expect((await screen.findByRole("alert")).textContent).toContain("refused");
});

test("shows the organization's bot usage", async () => {
  const core = stubCore({
    botUsage: async () => ({
      period: "2026-12-01",
      hours: 12,
      limit: 100,
      state: "ok",
      notices: [],
    }),
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      openBot={() => {}}
    />,
  );
  expect(await screen.findByRole("progressbar")).toBeDefined();
});
