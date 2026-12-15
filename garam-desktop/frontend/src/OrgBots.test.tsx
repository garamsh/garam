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
import { HostingState, RegistrationState } from "./registeredBots";
import { stubCore } from "./stubCore";
import { botRequestOf, hostingOf, registrationOf } from "./stubRegisteredBots";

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
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );
  expect(await screen.findByText("Waiting to join")).toBeTruthy();
  expect(screen.getByText("Acme bots")).toBeTruthy();
  expect(screen.getAllByText("Scribe").length).toBeGreaterThan(0);
  expect(screen.queryByText("Other")).toBeNull();
});

test("ends the active registration after asking", async () => {
  const endRegistered = vi.fn(async () => {});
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
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "End registration" }),
  );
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
      botsChanged={() => {}}
      paused={() => {}}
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
      botsChanged={() => {}}
      paused={() => {}}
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
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /Painter/ }));
  expect(screen.getByText("Paint walls.")).toBeTruthy();
  expect(screen.queryByText("Elsewhere")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));
  await waitFor(() => expect(acceptBotRequest).toHaveBeenCalledWith("q1"));
  expect((await screen.findByRole("status")).textContent).toBe(
    "Accepted. Painter belongs to Acme, and this PC hosts it.",
  );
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
      botsChanged={() => {}}
      paused={() => {}}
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
      botsChanged={() => {}}
      paused={() => {}}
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
      botsChanged={() => {}}
      paused={() => {}}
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
      botsChanged={() => {}}
      paused={() => {}}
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
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );
  expect(await screen.findByRole("progressbar")).toBeDefined();
});

test("an active registration shows the bot's own screen, and a pause is the shell's to undo", async () => {
  const stop = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const paused = vi.fn();
  const painter = {
    name: "painter",
    owner: "",
    origin: "file",
    revision: "",
    role: "Paints",
    stopped: false,
    stopping: false,
    available: {
      status: "True",
      reason: "Available",
      since: "2026-12-05T14:02:00",
    },
    fault: "",
    activity: { finished: [] },
  } as unknown as Bot;
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Painter",
        state: RegistrationState.StateActive,
        bot: "painter",
      }),
    ],
    stop,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      bots={[painter]}
      botsChanged={() => {}}
      paused={paused}
    />,
  );

  expect(await screen.findByRole("tab", { name: "Work" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: "Settings" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Pause" }));
  fireEvent.click(
    await screen.findByRole("button", { name: "Pause after this task" }),
  );

  await waitFor(() =>
    expect(stop).toHaveBeenCalledWith("painter", "after-current"),
  );
  expect(paused).toHaveBeenCalled();
});

test("says so where this PC no longer holds the bot of an active registration", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Painter",
        state: RegistrationState.StateActive,
        bot: "painter",
      }),
    ],
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      bots={[]}
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );

  expect(await screen.findByText(/no longer/i)).toBeTruthy();
});

test("an acceptance hosts the bot on this PC, and says so where the hosting is not done yet", async () => {
  const hostBotRequest = vi.fn(async () => {
    throw new Error("garam.sh is not reachable");
  });
  const core = stubCore({
    botRequests: async () => [botRequestOf({ id: "q1", name: "Painter" })],
    hostBotRequest,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /Painter/ }));
  fireEvent.click(screen.getByRole("button", { name: "Accept" }));

  await waitFor(() => expect(hostBotRequest).toHaveBeenCalledWith("q1"));
  expect((await screen.findByRole("status")).textContent).toMatch(
    /Accepted, but this PC couldn’t host Painter yet/,
  );
});

test("a stopped hosted bot starts again, and is given back after asking", async () => {
  const startHosted = vi.fn(async (id: string) => hostingOf({ id }));
  const returnHosted = vi.fn(async (id: string) =>
    hostingOf({ id, state: HostingState.StateReturned }),
  );
  const core = stubCore({
    hostedBots: async () => [
      hostingOf({
        id: "h1",
        name: "Painter",
        state: HostingState.StateStopped,
      }),
      hostingOf({ id: "h2", name: "Gone", state: HostingState.StateReturned }),
      hostingOf({ id: "h3", name: "Elsewhere", organization: "o2" }),
    ],
    startHosted,
    returnHosted,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      botsChanged={() => {}}
      paused={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /Painter/ }));
  expect(screen.getAllByText("Stopped").length).toBeGreaterThan(0);
  expect(screen.queryByText("Gone")).toBeNull();
  expect(screen.queryByText("Elsewhere")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Start" }));
  await waitFor(() => expect(startHosted).toHaveBeenCalledWith("h1"));

  fireEvent.click(screen.getByRole("button", { name: "Give back" }));
  expect(await screen.findByText("Give Painter back to Acme?")).toBeTruthy();
  expect(returnHosted).not.toHaveBeenCalled();
  fireEvent.click(
    screen.getAllByRole("button", { name: "Give back" }).at(-1) as HTMLElement,
  );
  await waitFor(() => expect(returnHosted).toHaveBeenCalledWith("h1"));
});
