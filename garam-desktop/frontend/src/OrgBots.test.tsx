import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BOT_STATUS } from "@garam/design/lib/bot-status";

import { AvailabilityStatus } from "./hub";
import { orgEn } from "./messages.org.en";
import { OrgBots } from "./OrgBots";
import type { Bot } from "./place";
import { RegistrationState } from "./registeredBots";
import { stubCore } from "./stubCore";
import { registrationOf } from "./stubRegisteredBots";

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

test("offers a bot into the workspace kind the person chose", async () => {
  const offerBot = vi.fn(async (organization: string, name: string) =>
    registrationOf({ organization, name }),
  );
  const core = stubCore({
    ...withBots(["mira"]),
    offerBot,
    workspaceKinds: async () => [
      { kind: "host_sandbox", ready: true, message: "" },
      { kind: "microvm", ready: true, message: "" },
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
    target: { value: "microvm" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Offer" }));
  await waitFor(() =>
    expect(offerBot).toHaveBeenCalledWith("o1", "mira", "Paint.", "microvm"),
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

test("shows the stops of the organization's bots", async () => {
  const core = stubCore({
    botUsage: async () => ({ period: "2026-12-01", notices: [] }),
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
  expect(
    await screen.findByRole("region", { name: "Bot stops" }),
  ).toBeDefined();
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

// A bot the organization placed on a cluster, as the platform lists it.
const placed = (id: string, name: string) => ({
  grn: `grn:o1/iam/bot/${id}`,
  org: "o1",
  name,
  namespace: "team",
  instance: "grn:o1/iam/instance/9f",
  instanceName: "lab-1",
});

test("lists the bots on the organization's clusters with their place and state in the console's words", async () => {
  const chatBotAvailability = vi.fn(async (bot: { name: string }) => {
    if (bot.name === "Dot") throw new Error("refused");
    return {
      status:
        bot.name === "Cleo"
          ? AvailabilityStatus.StatusTrue
          : AvailabilityStatus.StatusUnknown,
      reason: bot.name === "Cleo" ? "Ready" : "PlaceUnreachable",
      version: 1,
      since: "",
      lastContactAt: null,
    };
  });
  const core = stubCore({
    chatBots: async (org: string) =>
      org === "o1"
        ? [placed("c", "Cleo"), placed("e", "Eli"), placed("d", "Dot")]
        : [],
    chatBotAvailability,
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

  expect(await screen.findByText("On clusters")).toBeTruthy();
  expect(
    (await screen.findByRole("button", { name: /^Cleo/ })).textContent,
  ).toBe("Cleolab-1Working");
  expect(screen.getByRole("button", { name: /^Eli/ }).textContent).toBe(
    "Elilab-1Place offline",
  );
  expect(screen.getByRole("button", { name: /^Dot/ }).textContent).toBe(
    "Dotlab-1Not checked",
  );
  expect(screen.queryByText("No bots yet.")).toBeNull();
});

test("opens the chat with a bot on a cluster, named by its place and with no files", async () => {
  const send = vi.fn(async () => {});
  const core = stubCore({
    chatBots: async () => [placed("c", "Cleo"), placed("e", "Eli")],
    chatBotAvailability: async () => ({
      status: AvailabilityStatus.StatusTrue,
      reason: "Ready",
      version: 1,
      since: "",
      lastContactAt: null,
    }),
    send,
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
  // The first shows with nothing chosen.
  await screen.findByRole("heading", { level: 1, name: "Cleo" });

  fireEvent.click(await screen.findByRole("button", { name: /^Eli/ }));
  await screen.findByRole("heading", { level: 1, name: "Eli" });
  expect(screen.queryByRole("button", { name: "Attach files" })).toBeNull();
  fireEvent.change(screen.getByLabelText("Message to Eli"), {
    target: { value: "Hi" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() =>
    expect(send).toHaveBeenCalledWith("grn:o1/iam/bot/e", "Hi"),
  );
});

test("says so when the bots on the clusters could not be read", async () => {
  const core = stubCore({
    chatBots: async () => {
      throw new Error("offline");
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

  expect(
    await screen.findByText("Couldn’t read the bots on the clusters: offline"),
  ).toBeTruthy();
});

test("says each state of a bot on a cluster in the word the console shows it with", () => {
  for (const [state, { label }] of Object.entries(BOT_STATUS)) {
    expect(orgEn[`orgBots.state.${state}` as keyof typeof orgEn]).toBe(label);
  }
});
