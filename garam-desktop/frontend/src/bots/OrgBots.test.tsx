import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BOT_STATUS } from "@garam/design/lib/bot-status";

import { AvailabilityStatus } from "../core/hub";
import { orgEn } from "../orgs/messages.org.en";
import { BotSeatAsk } from "./BotSeatAsk";
import { OrgBots } from "./OrgBots";
import { WithheldKind } from "../core/registeredBots";
import type { Bot, Core } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import type { SeatView } from "../core/registeredBots";
import { stubCore } from "../testing/stubCore";
import { registrationOf } from "../testing/stubRegisteredBots";

afterEach(cleanup);

const org = { id: "o1", name: "Acme" };

// A bot of this PC, at work.
const own = (name: string, over: Partial<Bot> = {}) =>
  ({
    name,
    owner: "",
    origin: "file",
    revision: "",
    role: "",
    harness: "claude-code",
    model: "",
    stopped: false,
    stopping: false,
    available: {
      status: "True",
      reason: "Available",
      since: "2026-12-05T14:02:00",
    },
    fault: "",
    activity: { finished: [] },
    ...over,
  }) as unknown as Bot;

const withBots = (names: string[]) => ({
  listBots: async () => ({
    state: "read" as never,
    bots: names.map((name) => own(name)),
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  readBot: async () =>
    ({ settings: { definition: { soul: "Paint." } } }) as never,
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

const ready = async () => ({
  status: AvailabilityStatus.StatusTrue,
  reason: "Ready",
  version: 1,
  since: "",
  lastContactAt: null,
});

// A field of the application's form, by its label.
const field = (dialog: HTMLElement, label: string) =>
  within(dialog).getByLabelText(label) as HTMLInputElement;

// A seat of the organization's that this PC runs the bot in.
const seatHere = (bot: string, organization = org.id) =>
  ({
    organization,
    id: `seat-${bot}`,
    slug: `reg-${bot}`,
    state: "filled",
    terms: { version: 1, name: bot, job: "" },
    accepted: null,
    here: true,
    bot,
    skillsWaiting: 0,
  }) as unknown as SeatView;

// The bots shown have seats here, unless outside says they are the
// person's own.
function show(
  core: Core,
  {
    bots,
    outside = false,
    offering = false,
    paused = () => {},
    chat = () => {},
    botsChanged = () => {},
  }: {
    bots?: Bot[];
    offering?: boolean;
    paused?: () => void;
    chat?: (bot: string) => void;
    botsChanged?: () => void;
    outside?: boolean;
  } = {},
) {
  const seats = core.seats;
  const held = outside ? [] : (bots ?? []).map((bot) => seatHere(bot.name));
  render(
    <OrgBots
      core={{ ...core, seats: async () => [...(await seats()), ...held] }}
      org={org}
      offering={offering}
      setOffering={() => {}}
      bots={bots}
      botsChanged={botsChanged}
      paused={paused}
      chat={chat}
    />,
  );
}

const list = () => screen.getByRole("table");
const row = (name: RegExp) => within(list()).getByRole("row", { name });

// Opens a bot's profile from the list.
const open = async (name: string) => {
  fireEvent.click(
    within(await screen.findByRole("table")).getByRole("button", { name }),
  );
  return await screen.findByRole("complementary", {
    name: `Profile of ${name}`,
  });
};

test("lists this PC's bots, the requests and the cluster's bots of this organization alone in one list, each with its AI and where it runs", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({ id: "b", name: "Scribe" }),
      registrationOf({ id: "c", name: "Other", organization: "o2" }),
    ],
    chatBots: async () => [
      {
        ...placed("c", "Cleo"),
        ai: { engine: "codex", company: "OpenAI", model: "gpt-9" },
      },
    ],
    chatBotAvailability: ready,
  });
  show(core, { bots: [own("painter")] });

  await screen.findByRole("row", { name: /Cleo/ });
  expect(row(/painter/).textContent).toBe("painterOnlineClaude CodeThis PC");
  expect(row(/Scribe/).textContent).toBe("ScribeWaitingNot known");
  expect(row(/Cleo/).textContent).toBe("CleoWorkinggpt-9Organization cluster");
  expect(screen.queryByText("Other")).toBeNull();
  // No chat is held here.
  expect(screen.queryByRole("textbox")).toBeNull();
});

test("ends the active registration from the bot's profile after asking", async () => {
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
  show(core, { bots: [own("painter")] });

  const profile = await open("painter");
  fireEvent.click(
    await within(profile).findByRole("button", { name: "End registration" }),
  );
  expect(endRegistered).not.toHaveBeenCalled();
  expect(
    screen.getByText(/The bot you offered it from is not touched/),
  ).toBeTruthy();
  fireEvent.click(
    within(screen.getByRole("alertdialog")).getByRole("button", {
      name: "End registration",
    }),
  );
  await waitFor(() => expect(endRegistered).toHaveBeenCalledWith("a"));
});

test("applies for a seat from a bot's own page, filled with its name and instructions", async () => {
  const applyForSeat = vi.fn(async () => {});
  const core = stubCore({ ...withBots(["mira"]), applyForSeat });
  render(<BotSeatAsk core={core} org={org} bot="mira" />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Apply for a seat in Acme" }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByText(/The bot you have now stays/)).toBeTruthy();
  await waitFor(() =>
    expect(field(dialog, "Instructions").value).toBe("Paint."),
  );
  expect(field(dialog, "Name").value).toBe("mira");
  fireEvent.click(within(dialog).getByRole("button", { name: "Apply" }));

  await waitFor(() =>
    expect(applyForSeat).toHaveBeenCalledWith("o1", {
      seat: "",
      version: 0,
      name: "mira",
      job: "",
      instructions: "Paint.",
    }),
  );
  expect(
    await screen.findByText(/An administrator of Acme reads it/),
  ).toBeTruthy();
});

test("offers no application with a bot a registration made", async () => {
  const registrations = vi.fn(async () => [
    registrationOf({
      id: "a",
      name: "Painter",
      state: RegistrationState.StateActive,
      bot: "painter",
      organization: "o2",
    }),
  ]);
  const core = stubCore({ registrations });
  render(
    <>
      <BotSeatAsk core={core} org={org} bot="painter" />
      <BotSeatAsk core={core} org={org} bot="mira" />
    </>,
  );

  // Control: a bot of the person's own is offered, once both are read.
  expect(
    await screen.findByRole("button", { name: "Apply for a seat in Acme" }),
  ).toBeTruthy();
  expect(registrations).toHaveBeenCalledTimes(2);
  expect(screen.getAllByRole("button")).toHaveLength(1);
});

test("lists only the bots of this PC the organization has, by the names the person gave them", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Painter",
        state: RegistrationState.StateActive,
        bot: "painter",
      }),
    ],
    seats: async () => [seatHere("ada"), seatHere("mina", "o2")],
    participants: async () =>
      [
        { id: "ada", name: "Ada Byron" },
        { id: "painter", name: "The Painter" },
      ] as never,
  });
  show(core, {
    bots: [own("ada"), own("painter"), own("mina"), own("nari")],
    outside: true,
  });

  await screen.findByRole("row", { name: /Ada Byron/ });
  expect(row(/The Painter/)).toBeDefined();
  expect(screen.queryByText("mina")).toBeNull();
  expect(screen.queryByText("nari")).toBeNull();
});

test("applies with the bot picked, whose instructions are written in the window where it has none", async () => {
  const applyForSeat = vi.fn(async () => {});
  const core = stubCore({
    ...withBots(["mira", "nari"]),
    readBot: async (name: string) =>
      ({
        settings: { definition: { soul: name === "mira" ? "Paint." : "" } },
      }) as never,
    applyForSeat,
  });
  show(core, { offering: true });
  const dialog = await screen.findByRole("dialog");
  await waitFor(() =>
    expect(field(dialog, "Instructions").value).toBe("Paint."),
  );
  fireEvent.change(await within(dialog).findByLabelText("Bot"), {
    target: { value: "nari" },
  });
  await waitFor(() => expect(field(dialog, "Name").value).toBe("nari"));
  expect(field(dialog, "Instructions").value).toBe("");
  const send = within(dialog).getByRole("button", { name: "Apply" });
  expect(send.hasAttribute("disabled")).toBe(true);
  fireEvent.change(field(dialog, "Instructions"), {
    target: { value: "Sing." },
  });
  fireEvent.click(send);
  await waitFor(() =>
    expect(applyForSeat).toHaveBeenCalledWith("o1", {
      seat: "",
      version: 0,
      name: "nari",
      job: "",
      instructions: "Sing.",
    }),
  );
});

test("shows the bot an organization ended no more, and its stops with no bot", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "e",
        name: "Gone",
        state: RegistrationState.StateEnded,
      }),
    ],
    botUsage: async () => ({ period: "2026-12-01", notices: [] }),
  });
  show(core);
  expect(await screen.findByText("No bots yet.")).toBeTruthy();
  expect(screen.queryByText("Gone")).toBeNull();
  expect(
    await screen.findByRole("region", { name: "Bot stops" }),
  ).toBeDefined();
});

test("says so when the registrations could not be read", async () => {
  const core = stubCore({
    registrations: async () => {
      throw new Error("refused");
    },
  });
  show(core);
  expect((await screen.findByRole("alert")).textContent).toContain("refused");
});

test("pauses a registered bot from its profile, and the pause is the shell's to undo", async () => {
  const stop = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const paused = vi.fn();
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
  show(core, { bots: [own("painter")], paused });

  const profile = await open("painter");
  fireEvent.click(within(profile).getByRole("button", { name: "Pause" }));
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
  show(core, { bots: [] });

  const profile = await open("Painter");
  expect(within(profile).getByText(/no longer/i)).toBeTruthy();
  expect(
    within(profile).getByRole("button", { name: "End registration" }),
  ).toBeTruthy();
});

test("says the state of each bot on a cluster in the console's words", async () => {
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
  show(core);

  await screen.findByRole("row", { name: /Cleo/ });
  expect(row(/Cleo/).textContent).toBe(
    "CleoWorkingNot knownOrganization cluster",
  );
  expect(row(/Eli/).textContent).toBe(
    "EliPlace offlineNot knownOrganization cluster",
  );
  expect(row(/Dot/).textContent).toBe(
    "DotNot checkedNot knownOrganization cluster",
  );
  expect(screen.queryByText("No bots yet.")).toBeNull();
});

test("a bot on a cluster opens in its profile, whose Chat goes to Chat", async () => {
  const chat = vi.fn();
  const core = stubCore({
    chatBots: async () => [placed("c", "Cleo"), placed("e", "Eli")],
    chatBotAvailability: ready,
  });
  show(core, { chat });

  const profile = await open("Eli");
  expect(within(profile).getByTitle("lab-1").textContent).toBe(
    "Organization cluster",
  );
  expect(screen.queryByRole("textbox")).toBeNull();
  fireEvent.click(within(profile).getByRole("button", { name: "Chat" }));

  expect(chat).toHaveBeenCalledWith("grn:o1/iam/bot/e");
});

test("starts and pauses the bots chosen, and only this PC's can be chosen", async () => {
  const stop = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const start = vi.fn(async () => ({ notReconnected: false }));
  const botsChanged = vi.fn();
  const core = stubCore({
    chatBots: async () => [placed("c", "Cleo")],
    chatBotAvailability: ready,
    stop,
    start,
  });
  show(core, {
    bots: [own("ada"), own("bea"), own("cal", { stopped: true })],
    botsChanged,
  });

  await screen.findByRole("row", { name: /Cleo/ });
  expect(within(row(/Cleo/)).queryByRole("checkbox")).toBeNull();
  fireEvent.click(screen.getByRole("checkbox", { name: "Choose ada" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Choose cal" }));
  const bar = screen.getByRole("toolbar", { name: "2 chosen" });

  fireEvent.click(within(bar).getByRole("button", { name: "Pause" }));
  await waitFor(() => expect(botsChanged).toHaveBeenCalled());
  expect(stop.mock.calls).toEqual([["ada", "after-current"]]);

  fireEvent.click(within(bar).getByRole("button", { name: "Start" }));
  await waitFor(() => expect(start).toHaveBeenCalled());
  expect(start.mock.calls).toEqual([["cal"]]);
});

test("says which bots chosen could not be paused, and pauses the rest", async () => {
  const stop = vi.fn(async (name: string) => {
    if (name === "ada") throw new Error("the daemon cannot be reached");
    return { afterCurrentUnsupported: name === "bea" };
  });
  const core = stubCore({ stop });
  show(core, { bots: [own("ada"), own("bea"), own("cal")] });

  fireEvent.click(await screen.findByRole("checkbox", { name: "Choose all" }));
  fireEvent.click(
    within(screen.getByRole("toolbar", { name: "3 chosen" })).getByRole(
      "button",
      { name: "Pause" },
    ),
  );

  await waitFor(() => expect(screen.getAllByRole("alert")).toHaveLength(2));
  const lines = screen.getAllByRole("alert").map((one) => one.textContent);
  expect(lines[0]).toContain("Couldn’t change ada");
  expect(lines[1]).toContain("Couldn’t change bea");
  expect(stop).toHaveBeenCalledWith("cal", "after-current");
});

test("reads until both lists answer, and where one fails lists the other under one line", async () => {
  let answer: (list: never[]) => void = () => {};
  const core = stubCore({
    registrations: () => new Promise((done) => (answer = done)),
    chatBots: async () => {
      throw new Error("the cluster is away");
    },
  });
  show(core, { bots: [own("painter")] });

  expect((await screen.findByRole("status")).getAttribute("aria-busy")).toBe(
    "true",
  );
  expect(screen.queryByRole("table")).toBeNull();

  await act(async () => answer([]));

  expect(row(/painter/)).toBeDefined();
  expect(screen.queryByRole("status")).toBeNull();
  const lines = screen.getAllByRole("alert");
  expect(lines).toHaveLength(1);
  expect(lines[0].textContent).toContain("the cluster is away");
});

test("says only that the bots could not be read where nothing was, with no empty list", async () => {
  const core = stubCore({
    registrations: async () => {
      throw new Error("refused");
    },
    chatBots: async () => {
      throw new Error("the cluster is away");
    },
  });
  show(core);

  const lines = await screen.findAllByRole("alert");
  expect(lines).toHaveLength(1);
  expect(lines[0].textContent).toContain("refused");
  expect(screen.queryByRole("table")).toBeNull();
  expect(screen.queryByText("No bots yet.")).toBeNull();
});

test("another organization opens with nothing chosen or picked", async () => {
  const props = {
    core: stubCore({
      seats: async () =>
        ["o1", "o2"].flatMap((of) => [
          seatHere("ada", of),
          seatHere("bea", of),
        ]),
    }),
    offering: false,
    setOffering: () => {},
    bots: [own("ada"), own("bea")],
    botsChanged: () => {},
    paused: () => {},
    chat: () => {},
  };
  const { rerender } = render(<OrgBots {...props} org={org} />);
  fireEvent.click(await screen.findByRole("checkbox", { name: "Choose bea" }));
  await open("ada");
  expect(screen.getByRole("toolbar", { name: "1 chosen" })).toBeDefined();

  rerender(<OrgBots {...props} org={{ id: "o2", name: "Globex" }} />);

  expect(
    (
      await screen.findByRole<HTMLInputElement>("checkbox", {
        name: "Choose bea",
      })
    ).checked,
  ).toBe(false);
  expect(screen.queryByRole("toolbar")).toBeNull();
  expect(screen.queryByRole("complementary")).toBeNull();
});

test("says each state of a bot on a cluster in the word the console shows it with", () => {
  for (const [state, { label }] of Object.entries(BOT_STATUS)) {
    expect(orgEn[`orgBots.state.${state}` as keyof typeof orgEn]).toBe(label);
  }
});

test("a registered bot that is not on this PC says the model garam answered, and no place", async () => {
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "b",
        name: "Scribe",
        bot: "scribe",
        state: RegistrationState.StateActive,
        ai: { engine: "codex", company: "OpenAI", model: "gpt-9" },
        aiToldAt: "2026-12-23T09:00:00Z",
      }),
    ],
  });
  show(core, { bots: [] });

  await screen.findByRole("row", { name: /Scribe/ });
  expect(row(/Scribe/).textContent).toBe("ScribeActivegpt-9");
  const profile = await open("Scribe");
  expect(await within(profile).findByText("gpt-9")).toBeDefined();
  expect(within(profile).queryByText(/OpenAI|As the PC|This PC/)).toBeNull();
  expect(within(profile).queryByText("On this PC")).toBeNull();
  // Control: the profile of one this PC holds says where it runs.
  cleanup();
  show(core, { bots: [own("scribe")] });
  expect(
    await within(await open("scribe")).findByText("On this PC"),
  ).toBeDefined();
});

test("chooses the bot another screen asked for, once, and says it did", async () => {
  const onOpened = vi.fn();
  const core = stubCore({
    chatBots: async () => [placed("d1", "indexer")],
    chatBotAvailability: ready,
  });
  render(
    <OrgBots
      core={core}
      org={org}
      offering={false}
      setOffering={() => {}}
      botsChanged={() => {}}
      paused={() => {}}
      chat={() => {}}
      opened={{ id: "grn:o1/iam/bot/d1" }}
      onOpened={onOpened}
    />,
  );

  expect(
    await screen.findByRole("complementary", { name: "Profile of indexer" }),
  ).toBeDefined();
  expect(onOpened).toHaveBeenCalledTimes(1);
});

test("says what was taken from a bot and closes it for what was shown", async () => {
  const seenWithheld = vi.fn(async () => {});
  const withheld = [
    { kind: WithheldKind.GivenConnector, id: "c1", name: "notion" },
    { kind: WithheldKind.GivenSecret, id: "s1", name: "API_KEY" },
  ];
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "a",
        name: "Painter",
        state: RegistrationState.StateActive,
        bot: "painter",
        withheld,
      }),
    ],
    seenWithheld,
  });
  show(core, { bots: [own("painter")] });

  const profile = await open("painter");
  await within(profile).findByText("Connector notion");
  expect(within(profile).getByText("Secret API_KEY")).toBeTruthy();
  fireEvent.click(within(profile).getByRole("button", { name: "OK" }));
  await waitFor(() => expect(seenWithheld).toHaveBeenCalledWith("a", withheld));
});

const away = (over: Record<string, unknown> = {}) =>
  ({
    organization: "o1",
    id: "s1",
    slug: "reg-s1",
    state: "filled",
    terms: { version: 1, name: "Support", job: "" },
    accepted: null,
    pc: { id: "pc2", name: "desk" },
    here: false,
    bot: "",
    ...over,
  }) as unknown as SeatView;

test("moves the bot of a seat that another PC runs to this PC after one question", async () => {
  const bringSeatBot = vi.fn(async () => {});
  const core = stubCore({
    ...withBots(["mira"]),
    seats: async () => [away({ bot: "mira" })],
    bringSeatBot,
  });
  show(core, { bots: [own("mira")] });

  const profile = await open("mira");
  fireEvent.click(
    await within(profile).findByRole("button", { name: "Move to this PC" }),
  );
  const window = await screen.findByRole("dialog");
  expect(
    within(window).getByText(
      "The bot on the other PC stops once that PC connects. Its memory there does not come along.",
    ),
  ).toBeDefined();
  expect(bringSeatBot).not.toHaveBeenCalled();
  const move = within(window).getByRole("button", { name: "Move" });
  await waitFor(() => expect(move.hasAttribute("disabled")).toBe(false));
  fireEvent.click(move);

  await waitFor(() =>
    expect(bringSeatBot).toHaveBeenCalledWith("o1", "s1", expect.anything()),
  );
});

test("says in a bot's profile how many skills wait to be accepted for it", async () => {
  const core = stubCore({
    ...withBots(["mira"]),
    seats: async () => [away({ bot: "mira", here: true, skillsWaiting: 2 })],
  });
  show(core, { bots: [own("mira")] });

  const profile = await open("mira");
  expect(await within(profile).findByText("Skills to accept: 2")).toBeDefined();
});

test("lists a seat's bot this PC holds none of, and says why a move of it failed", async () => {
  const bringSeatBot = vi.fn(async () => {
    throw new Error("the seat moved meanwhile");
  });
  const core = stubCore({
    seats: async () => [away()],
    listAccounts: (async () => ({
      accounts: [{ id: "a1", label: "sam", state: "ready", kind: "key" }],
    })) as never,
    bringSeatBot,
  });
  show(core, { bots: [] });

  const profile = await open("Support");
  fireEvent.click(
    within(profile).getByRole("button", { name: "Move to this PC" }),
  );
  const window = await screen.findByRole("dialog");
  const move = within(window).getByRole("button", { name: "Move" });
  await waitFor(() => expect(move.hasAttribute("disabled")).toBe(false));
  fireEvent.click(move);

  expect(
    await within(window).findByText(/the seat moved meanwhile/),
  ).toBeDefined();
});

test("moves no bot to a PC in developer mode, one it keeps included", async () => {
  const stub = stubCore({});
  const core = stubCore({
    ...withBots(["mira"]),
    seats: async () => [away({ bot: "mira" })],
    daemonStatus: async () => {
      const daemon = await stub.daemonStatus();
      return {
        ...daemon,
        status: {
          ...daemon.status,
          developerModeKnown: true,
          developerMode: true,
        },
      };
    },
  });
  show(core, { bots: [own("mira")] });

  const profile = await open("mira");
  fireEvent.click(
    await within(profile).findByRole("button", { name: "Move to this PC" }),
  );
  const window = await screen.findByRole("dialog");

  expect(
    await within(window).findByText(
      "You cannot move it while a bot on this PC has isolation off",
    ),
  ).toBeDefined();
  expect(
    within(window)
      .getByRole("button", { name: "Move" })
      .hasAttribute("disabled"),
  ).toBe(true);
});

test("says why a PC with no account cannot take a seat's bot", async () => {
  const core = stubCore({
    seats: async () => [away()],
    listAccounts: (async () => ({ accounts: [] })) as never,
  });
  show(core, { bots: [] });

  const profile = await open("Support");
  fireEvent.click(
    within(profile).getByRole("button", { name: "Move to this PC" }),
  );

  expect(
    await within(await screen.findByRole("dialog")).findByText(
      /no AI account for it/,
    ),
  ).toBeDefined();
});

test("says that the seats' bots on other PCs could not be read", async () => {
  const core = stubCore({
    seats: async () => {
      throw new Error("down");
    },
  });
  show(core, { bots: [] });

  expect(
    await screen.findByText("Could not read the seats' bots on other PCs"),
  ).toBeDefined();
});

test("Delete on the row of a bot of this PC asks in that bot's profile", async () => {
  show(stubCore(), { bots: [own("painter")] });

  fireEvent.keyDown(
    await screen.findByRole("button", { name: "Menu of painter" }),
    { key: "Enter" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Delete" }));

  expect(
    await screen.findByRole("alertdialog", { name: "Delete painter?" }),
  ).toBeDefined();
});
