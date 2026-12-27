import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Automations } from "./Automations";
import {
  type Automation,
  type AutomationDraft,
  Every,
  type HubCore,
  Kind,
  type Participant,
  type Schedule,
} from "../core/hub";
import { translate } from "../i18n";
import { StopSwitchOpener } from "../lib/stopSwitchOpener";
import { scheduleWords } from "./schedule";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const org = { scope: "org", senders: null, contains: null };

const daily: Automation = {
  id: "a1",
  spec: {
    bot: "ada",
    schedule: { every: Every.EveryDay, interval: 0, at: "09:00", days: null },
    on: true,
    when: org,
    allow: { tools: ["list_inbox"], outputs: ["mail"] },
  },
  instruction: "Summarise yesterday's mail",
  status: {
    lastFiredAt: "2026-12-11T09:00:00",
    nextAt: "2026-12-12T09:00:00",
    error: "",
    held: false,
    unchecked: false,
    restart: false,
    checkKey: false,
    address: "",
    waiting: "",
  },
};

// A hub that keeps automations as the core does: a change or a turn
// answers when it fires next, which is none while off.
function hubWith(first: Automation[], over: Partial<HubCore> = {}) {
  let all = first;
  let made = 0;
  const kept = (id: string, draft: AutomationDraft): Automation => ({
    ...draft,
    id,
    status: {
      lastFiredAt: all.find((one) => one.id === id)?.status.lastFiredAt ?? null,
      nextAt: draft.spec.on ? "2026-12-14T08:30:00" : null,
      error: "",
      held: false,
      unchecked: false,
      restart: false,
      checkKey: false,
      // As the core's list fills it for one a request starts.
      address: draft.spec.webhook ? `https://garam.sh/h/${id}` : "",
      waiting: "",
    },
  });
  const core: HubCore = {
    ...stubHub,
    ...stubOrganization,
    ...stubRegisteredBots,
    participants: async () => [
      who("owner", Kind.KindPerson, "Sam"),
      who("ada", Kind.KindBot, "Ada"),
      who("bo", Kind.KindBot, "Bo"),
    ],
    automations: async () => all,
    automationFolder: async () => "/home/sam/.local/share/garam/automations",
    createAutomation: vi.fn(async (draft: AutomationDraft) => {
      const one = kept(`new${++made}`, draft);
      all = [...all, one];
      return one;
    }),
    changeAutomation: vi.fn(async (id: string, draft: AutomationDraft) => {
      const one = kept(id, draft);
      all = all.map((old) => (old.id === id ? one : old));
      return one;
    }),
    removeAutomation: vi.fn(async (id: string) => {
      all = all.filter((one) => one.id !== id);
    }),
    ...over,
  };
  return core;
}

test("with no bot, says once that a bot comes first and offers no automation to make", async () => {
  // Control: with a bot, the empty list says so and offers making one.
  render(<Automations core={hubWith([])} />);
  await screen.findByText("No automations yet.");
  expect(screen.getByRole("button", { name: "New automation" })).toBeDefined();
  cleanup();

  render(
    <Automations
      core={hubWith([], {
        participants: async () => [who("owner", Kind.KindPerson, "Sam")],
      })}
    />,
  );

  await screen.findByText("An automation runs a bot. Make a bot first.");
  expect(screen.queryByText("No automations yet.")).toBeNull();
  expect(screen.queryByRole("button", { name: "New automation" })).toBeNull();
});

test("creates a weekly automation for the chosen bot and lists it", async () => {
  const core = hubWith([]);
  render(<Automations core={core} />);
  await screen.findByText("No automations yet.");
  const create = screen.getByRole("button", { name: "New automation" });
  await waitFor(() => expect(create).toHaveProperty("disabled", false));
  fireEvent.click(create);

  fireEvent.change(screen.getByLabelText("Bot"), { target: { value: "bo" } });
  fireEvent.change(screen.getByLabelText("Repeats"), {
    target: { value: "weekly" },
  });
  fireEvent.change(screen.getByLabelText("At"), {
    target: { value: "08:30" },
  });
  fireEvent.click(screen.getByLabelText("Friday"));
  fireEvent.click(screen.getByLabelText("Monday"));
  const save = screen.getByRole("button", { name: "Create automation" });
  expect(save).toHaveProperty("disabled", true);
  fireEvent.change(screen.getByLabelText("Instruction"), {
    target: { value: "Plan the week" },
  });
  fireEvent.click(screen.getByLabelText("Mail"));
  fireEvent.change(screen.getByLabelText("Other tools"), {
    target: { value: "list_inbox, read_mail ," },
  });
  fireEvent.click(save);

  expect(core.createAutomation).toHaveBeenCalledWith({
    spec: {
      bot: "bo",
      schedule: {
        every: Every.EveryWeek,
        interval: 0,
        at: "08:30",
        days: [5, 1],
      },
      on: true,
      when: org,
      allow: {
        tools: ["list_inbox", "read_mail"],
        outputs: ["mail"],
        all: false,
      },
    },
    instruction: "Plan the week",
  });
  const row = within(
    await screen.findByRole("list", { name: "Automations" }),
  ).getByRole("listitem", { name: "Bo" });
  expect(
    within(row).getByText("Every Monday and Friday at 08:30"),
  ).toBeTruthy();
  expect(within(row).getByText("Plan the week")).toBeTruthy();
  expect(within(row).getByText("Never")).toBeTruthy();
  expect(within(row).getByText(/Mon, Dec 14,? 08:30/)).toBeTruthy();
});

test("says in one line why a held automation does not run", async () => {
  const why = "Not run by itself: this bot does not run on an API key.";
  render(<Automations core={hubWith([daily])} />);
  await screen.findByRole("list", { name: "Automations" });
  expect(screen.queryByText(why)).toBeNull();
  cleanup();

  const held = { ...daily, status: { ...daily.status, held: true } };
  render(<Automations core={hubWith([held])} />);

  expect(await screen.findByText(why)).toBeTruthy();
  expect(screen.queryByText("Next")).toBeNull();
  cleanup();

  const unread = { ...held, status: { ...held.status, unchecked: true } };
  render(<Automations core={hubWith([unread])} />);

  expect(
    await screen.findByText(
      "Not run by itself: could not check how this bot signs in.",
    ),
  ).toBeTruthy();
  expect(screen.queryByText(why)).toBeNull();
  cleanup();

  const given = { ...held, status: { ...held.status, restart: true } };
  render(<Automations core={hubWith([given])} />);

  expect(await screen.findByText(/Restart the bot to run this\./)).toBeTruthy();
  expect(screen.queryByText(why)).toBeNull();
  cleanup();

  const broken = { ...held, status: { ...held.status, checkKey: true } };
  render(<Automations core={hubWith([broken])} />);

  expect(await screen.findByText(/Check the key’s value/)).toBeTruthy();
  expect(screen.queryByText(why)).toBeNull();
});

test("keeps the form and says why when the hub refuses the text", async () => {
  const core = hubWith([], {
    createAutomation: async () => {
      throw new Error("the text is longer than a message to a bot takes");
    },
  });
  render(<Automations core={core} />);
  const create = await screen.findByRole("button", { name: "New automation" });
  await waitFor(() => expect(create).toHaveProperty("disabled", false));
  fireEvent.click(create);
  fireEvent.change(screen.getByLabelText("Repeats"), {
    target: { value: "minutes" },
  });
  fireEvent.change(screen.getByLabelText("Minutes between"), {
    target: { value: "15" },
  });
  fireEvent.change(screen.getByLabelText("Instruction"), {
    target: { value: "A very long text" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create automation" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save the automation: the text is longer than a message to a bot takes",
  );
  expect(
    (screen.getByLabelText("Instruction") as HTMLTextAreaElement).value,
  ).toBe("A very long text");
});

test("shows an automation's last firing and its next one", async () => {
  render(<Automations core={hubWith([daily])} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  expect(within(row).getByText("Every day at 09:00")).toBeTruthy();
  expect(within(row).getByText(/Fri, Dec 11,? 09:00/)).toBeTruthy();
  expect(within(row).getByText(/Sat, Dec 12,? 09:00/)).toBeTruthy();
});

test("says why an automation's last firing failed", async () => {
  const failed: Automation = {
    ...daily,
    status: { ...daily.status, error: "the daemon is not running" },
  };
  render(<Automations core={hubWith([failed])} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  expect(within(row).getByRole("alert").textContent).toBe(
    "The last firing failed: the daemon is not running",
  );
});

test("says in the line that a bot's model keeps it from running", async () => {
  const unfit: Automation = {
    ...daily,
    status: { ...daily.status, error: "model" },
  };
  render(<Automations core={hubWith([unfit])} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  expect(within(row).getByRole("alert").textContent).toBe(
    "Not run: the key doesn’t allow this bot’s model. Choose one in its chat.",
  );
});

test("an automation from before keeps allowing every tool until that is unticked", async () => {
  const before: Automation = {
    ...daily,
    spec: { ...daily.spec, allow: { tools: null, outputs: null, all: true } },
  };
  const core = hubWith([before]);
  render(<Automations core={core} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  fireEvent.click(within(row).getByRole("button", { name: "Change" }));
  const every = screen.getByLabelText(
    "Allow every tool, as this automation did before it was a file",
  );
  expect(screen.queryByLabelText("Mail")).toBeNull();
  fireEvent.click(every);
  fireEvent.click(screen.getByLabelText("Chat"));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
    spec: {
      ...before.spec,
      allow: { tools: [], outputs: ["chat"], all: false },
    },
    instruction: before.instruction,
  });
});

test("changes an automation's text and keeps the rest", async () => {
  const core = hubWith([daily]);
  render(<Automations core={core} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  fireEvent.click(within(row).getByRole("button", { name: "Change" }));
  fireEvent.change(screen.getByLabelText("Instruction"), {
    target: { value: "Summarise today's mail" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
    spec: {
      ...daily.spec,
      allow: { tools: ["list_inbox"], outputs: ["mail"], all: false },
    },
    instruction: "Summarise today's mail",
  });
  expect(await screen.findByText("Summarise today's mail")).toBeTruthy();
});

test("saves only what the person changed over what was changed while the form was left", async () => {
  const core = hubWith([daily]);
  const screenOf = (
    <HeldFor account="sam">
      <Automations core={core} />
    </HeldFor>
  );
  const first = render(screenOf);
  fireEvent.click(await screen.findByRole("button", { name: "Change" }));
  fireEvent.change(screen.getByLabelText("At"), {
    target: { value: "10:30" },
  });
  first.unmount();
  const spec = {
    ...daily.spec,
    on: false,
    allow: { tools: ["send_mail"], outputs: ["chat"] },
  };
  await core.changeAutomation("a1", { spec, instruction: "Said elsewhere" });

  render(screenOf);
  const text = await screen.findByLabelText<HTMLTextAreaElement>("Instruction");
  expect(text.value).toBe("Said elsewhere");
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(core.changeAutomation).toHaveBeenLastCalledWith("a1", {
    spec: {
      ...spec,
      schedule: { ...daily.spec.schedule, at: "10:30" },
      allow: { ...spec.allow, all: false },
    },
    instruction: "Said elsewhere",
  });
});

test("turns an automation off and on again", async () => {
  const core = hubWith([daily]);
  render(<Automations core={core} />);
  fireEvent.click(await screen.findByRole("button", { name: "Turn off" }));

  expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
    spec: { ...daily.spec, on: false },
    instruction: daily.instruction,
  });
  const row = screen.getByRole("listitem", { name: "Ada" });
  expect(await within(row).findByText("Off")).toBeTruthy();
  expect(within(row).getByText("None while off")).toBeTruthy();

  fireEvent.click(within(row).getByRole("button", { name: "Turn on" }));
  await waitFor(() => expect(within(row).queryByText("Off")).toBeNull());
});

test("removes an automation only once the owner confirms", async () => {
  const kept: Automation = {
    ...daily,
    id: "a2",
    spec: { ...daily.spec, bot: "bo" },
    instruction: "Tidy",
  };
  const core = hubWith([daily, kept]);
  render(<Automations core={core} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });

  fireEvent.click(within(row).getByRole("button", { name: "Remove" }));
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(core.removeAutomation).not.toHaveBeenCalled();

  fireEvent.click(within(row).getByRole("button", { name: "Remove" }));
  const dialog = await screen.findByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Remove" }));

  expect(core.removeAutomation).toHaveBeenCalledWith("a1");
  await waitFor(() =>
    expect(screen.queryByRole("listitem", { name: "Ada" })).toBeNull(),
  );
  expect(screen.getByRole("listitem", { name: "Bo" })).toBeTruthy();
});

test("says a schedule in words", () => {
  const of = (schedule: Partial<Schedule>) =>
    scheduleWords((word, values) => translate("en", word, values), {
      every: Every.EveryDay,
      interval: 0,
      at: "",
      days: null,
      ...schedule,
    });
  expect(of({ every: Every.EveryMinutes, interval: 1 })).toBe("Every minute");
  expect(of({ every: Every.EveryMinutes, interval: 15 })).toBe(
    "Every 15 minutes",
  );
  expect(of({ every: Every.EveryHours, interval: 1 })).toBe("Every hour");
  expect(of({ every: Every.EveryHours, interval: 6 })).toBe("Every 6 hours");
  expect(of({ at: "07:45" })).toBe("Every day at 07:45");
  expect(of({ every: Every.EveryWeek, at: "09:00", days: [0] })).toBe(
    "Every Sunday at 09:00",
  );
  expect(of({ every: Every.EveryWeek, at: "09:00", days: [0, 3, 5] })).toBe(
    "Every Wednesday, Friday and Sunday at 09:00",
  );
});

const outside: Automation = {
  ...daily,
  id: "a3",
  spec: {
    ...daily.spec,
    schedule: null,
    webhook: true,
    allow: { tools: [], outputs: [] },
  },
  instruction: "Read the request",
  status: {
    ...daily.status,
    nextAt: null,
    address: "https://garam.sh/h/A3",
  },
};

async function openNew() {
  const create = await screen.findByRole("button", { name: "New automation" });
  await waitFor(() => expect(create).toHaveProperty("disabled", false));
  fireEvent.click(create);
  fireEvent.change(screen.getByLabelText("Repeats"), {
    target: { value: "webhook" },
  });
  fireEvent.change(screen.getByLabelText("Instruction"), {
    target: { value: "Read the request" },
  });
}

test.each([
  ["signedOut", "Sign in to garam to use this"],
  ["organization", "A bot in an organization cannot be used"],
  ["subscription", "A bot on a subscription cannot be used"],
  ["noModelKey", "This bot has no API key to use"],
])("says why no request can start one: %s", async (word, words) => {
  render(
    <Automations
      core={hubWith([], { automationUnusable: async () => word })}
    />,
  );
  await openNew();

  expect(await screen.findByText(words)).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "Create automation" }),
  ).toHaveProperty("disabled", true);
});

test("saves one a request starts with no schedule, and shows its secret once", async () => {
  const hookAutomation = vi.fn(async () => ({
    address: "https://garam.sh/h/new1",
    secret: "s3cret-once",
  }));
  const replaceAutomationSecret = vi.fn(async () => "s3cret-next");
  const core = hubWith([], { hookAutomation, replaceAutomationSecret });
  const screens = () => (
    <HeldFor account="me">
      <Automations core={core} />
    </HeldFor>
  );
  const shown = render(screens());
  await openNew();

  expect(screen.queryByLabelText("At")).toBeNull();
  expect(screen.queryByLabelText("Other tools")).toBeNull();
  expect(
    screen.getByText(
      "The bot reads a request as material alone, with no files, commands or internet.",
    ),
  ).toBeTruthy();
  const save = screen.getByRole("button", { name: "Create automation" });
  await waitFor(() => expect(save).toHaveProperty("disabled", false));
  fireEvent.click(save);

  expect(await screen.findByText("s3cret-once")).toBeTruthy();
  expect(core.createAutomation).toHaveBeenCalledWith({
    spec: {
      bot: "ada",
      schedule: null,
      webhook: true,
      on: true,
      when: org,
      allow: { tools: [], outputs: [], all: false },
    },
    instruction: "Read the request",
  });
  expect(hookAutomation).toHaveBeenCalledWith("new1");
  expect(screen.getByText("https://garam.sh/h/new1")).toBeTruthy();
  expect(screen.getByText("Shown only now")).toBeTruthy();

  // Left and come back to.
  shown.unmount();
  render(screens());
  expect(
    await screen.findByRole("button", { name: "Replace secret" }),
  ).toBeTruthy();
  expect(screen.queryByText("s3cret-once")).toBeNull();
  expect(screen.queryByText("Shown only now")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Replace secret" }));
  const dialog = await screen.findByRole("alertdialog");
  expect(
    within(dialog).getByText("The current secret stops working at once."),
  ).toBeTruthy();
  expect(replaceAutomationSecret).not.toHaveBeenCalled();
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Replace secret" }),
  );
  expect(await screen.findByText("s3cret-next")).toBeTruthy();
});

test("offers to make the address of one that has none", async () => {
  const hookAutomation = vi.fn(async () => ({
    address: "https://garam.sh/h/A3",
    secret: "s3cret",
  }));
  const bare = { ...outside, status: { ...outside.status, address: "" } };
  render(<Automations core={hubWith([bare], { hookAutomation })} />);
  fireEvent.click(await screen.findByRole("button", { name: "Change" }));

  expect(screen.queryByRole("button", { name: "Replace secret" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Make the address" }));
  expect(await screen.findByText("https://garam.sh/h/A3")).toBeTruthy();
});

test("lists one a request starts with no next firing", async () => {
  render(<Automations core={hubWith([outside])} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });

  expect(within(row).getByText("When a request comes in")).toBeTruthy();
  expect(within(row).queryByText("Next")).toBeNull();
});

test("says on a bot that the stop switch holds it", async () => {
  const open = vi.fn();
  render(
    <StopSwitchOpener.Provider value={open}>
      <Automations
        core={{
          ...stubHub,
          participants: async () => [who("ada", Kind.KindBot, "Ada")],
          automations: async () => [daily],
          stopSwitch: async () => ({ on: true }),
        }}
        bot="ada"
      />
    </StopSwitchOpener.Provider>,
  );

  expect(await screen.findByText("None while stopped")).toBeTruthy();
  expect(screen.getByText(/You have stopped what starts/)).toBeTruthy();
  // Each automation is still turned off and on by itself.
  expect(screen.getByRole("button", { name: "Turn off" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Turn off in Settings" }));
  expect(open).toHaveBeenCalledOnce();
});
