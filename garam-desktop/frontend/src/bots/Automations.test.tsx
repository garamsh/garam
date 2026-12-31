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

import {
  type Automation,
  type AutomationRow,
  Every,
  Kind,
  type RequestBarrier,
} from "../core/hub";
import { LanguageProvider } from "../i18n";
import { StopSwitchOpener } from "../lib/stopSwitchOpener";
import { Automations } from "./Automations";
import {
  choose,
  daily,
  hubWith,
  line,
  listed,
  openNew,
  org,
  pick,
  rowOf,
  status,
  who,
} from "../testing/automations";

afterEach(() => {
  cleanup();
  forgetHeld();
  localStorage.clear();
});

const job = () => screen.getByRole("textbox", { name: "Job" });
const create = () => screen.getByRole("button", { name: "Create" });
const save = () => screen.getByRole("button", { name: "Save" });

test("with no bot, offers making one and no automation", async () => {
  // Control: with a bot, the empty list offers making an automation.
  render(<Automations core={hubWith()} newBot={() => {}} />);
  await screen.findByText("No automations yet.");
  expect(screen.getByRole("button", { name: "New automation" })).toBeDefined();
  cleanup();

  const newBot = vi.fn();
  render(
    <Automations
      core={hubWith([], {
        participants: async () => [who("owner", Kind.KindPerson, "Sam")],
      })}
      newBot={newBot}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "New bot" }));
  expect(newBot).toHaveBeenCalledOnce();
  expect(screen.queryByRole("button", { name: "New automation" })).toBeNull();
});

test("starts a new one at 09:00 and allows nothing that is not ticked", async () => {
  const core = hubWith();
  render(<Automations core={core} />);
  await openNew();

  expect((screen.getByLabelText("At") as HTMLInputElement).value).toBe("09:00");
  expect(create()).toHaveProperty("disabled", true);
  fireEvent.change(job(), { target: { value: "Plan the day" } });
  fireEvent.click(create());

  await waitFor(() =>
    expect(core.createAutomation).toHaveBeenCalledWith({
      spec: {
        bot: "ada",
        schedule: {
          every: "daily",
          interval: 0,
          at: "09:00",
          days: null,
        },
        on: true,
        when: org,
        allow: { tools: [], outputs: [], all: false },
      },
      instruction: "Plan the day",
    }),
  );
});

test("makes a weekly one for the chosen bot with what was ticked and added", async () => {
  const core = hubWith([], {
    automationTools: async () => [{ name: "list_inbox", description: "" }],
  });
  render(<Automations core={core} />);
  await openNew();

  choose("Bot", "Bo");
  choose("Repeats", "On days of the week");
  fireEvent.change(screen.getByLabelText("At"), {
    target: { value: "08:30" },
  });
  fireEvent.change(job(), { target: { value: "Plan the week" } });
  // A week with no day starts nothing.
  expect(create()).toHaveProperty("disabled", true);
  fireEvent.click(screen.getByRole("button", { name: "Friday" }));
  fireEvent.click(screen.getByRole("checkbox", { name: /^Messages/ }));
  fireEvent.keyDown(screen.getByRole("button", { name: "Add" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "list_inbox" }));
  fireEvent.click(create());

  await waitFor(() =>
    expect(core.createAutomation).toHaveBeenCalledWith({
      spec: {
        bot: "bo",
        schedule: { every: "weekly", interval: 0, at: "08:30", days: [5] },
        on: true,
        when: org,
        allow: { tools: ["list_inbox"], outputs: ["mail"], all: false },
      },
      instruction: "Plan the week",
    }),
  );
});

test("opens from anywhere on a row and not from its checkbox", async () => {
  render(<Automations core={hubWith([daily])} />);
  const row = await listed(daily.instruction);

  fireEvent.click(within(row).getByRole("checkbox"));
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();

  fireEvent.click(within(row).getByText(daily.instruction));
  expect(save()).toBeDefined();
});

test("keeps the form and says why when saving is refused", async () => {
  const core = hubWith([], {
    createAutomation: async () => {
      throw new Error("too long");
    },
  });
  render(<Automations core={core} />);
  await openNew();
  fireEvent.change(job(), { target: { value: "A very long text" } });
  fireEvent.click(create());

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save it: too long",
  );
  expect((job() as HTMLTextAreaElement).value).toBe("A very long text");
});

test.each([
  [{ held: true }, "Not run by itself: this bot does not run on an API key."],
  [
    { held: true, unchecked: true },
    "Not run: how the bot signs in could not be read.",
  ],
  [{ held: true, restart: true }, "It runs once the bot is started again."],
  [{ held: true, checkKey: true }, "Check the bot’s model key."],
  [{ error: "model" }, "Not run: the bot’s key cannot use this model."],
  [{ error: "boom" }, "The last run failed: boom"],
])("says on its page why %o does not run", async (over, words) => {
  const one = { ...daily, status: { ...daily.status, ...over } };
  render(<Automations core={hubWith([one])} />);
  expect(screen.queryByText(words)).toBeNull();
  await pick(await listed(daily.instruction), "Edit");

  const said = screen.getByText(words);
  if ("held" in over)
    expect(
      said.parentElement!.querySelector(".lucide-triangle-alert"),
    ).not.toBeNull();
});

test("one from before keeps allowing every tool until that is unticked", async () => {
  const before: Automation = {
    ...daily,
    spec: { ...daily.spec, allow: { tools: null, outputs: null, all: true } },
  };
  const core = hubWith([before]);
  render(<Automations core={core} />);
  await pick(await listed(daily.instruction), "Edit");

  const every = screen.getByRole("checkbox", { name: /^Every tool/ });
  expect(screen.queryByRole("checkbox", { name: /^Messages/ })).toBeNull();
  fireEvent.click(every);
  fireEvent.click(screen.getByRole("checkbox", { name: /^Chat/ }));
  fireEvent.click(save());

  await waitFor(() =>
    expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
      spec: {
        ...before.spec,
        allow: { tools: [], outputs: ["chat"], all: false },
      },
      instruction: before.instruction,
    }),
  );
});

test("saves only what the person changed over what changed while the form was left", async () => {
  const core = hubWith([daily]);
  const screenOf = (
    <HeldFor account="sam">
      <Automations core={core} />
    </HeldFor>
  );
  const first = render(screenOf);
  await pick(await listed(daily.instruction), "Edit");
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
  expect(await screen.findByDisplayValue("Said elsewhere")).toBeTruthy();
  fireEvent.click(save());

  await waitFor(() =>
    expect(core.changeAutomation).toHaveBeenLastCalledWith("a1", {
      spec: {
        ...spec,
        schedule: { ...daily.spec.schedule, at: "10:30" },
        allow: { ...spec.allow, all: false },
      },
      instruction: "Said elsewhere",
    }),
  );
});

test("turns one off and on again from its row", async () => {
  const core = hubWith([daily]);
  render(<Automations core={core} />);
  await pick(await listed(daily.instruction), "Turn off");

  await waitFor(() =>
    expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
      spec: { ...daily.spec, on: false },
      instruction: daily.instruction,
    }),
  );
  const row = await listed(daily.instruction);
  await waitFor(() => expect(within(row).getByText("Off")).toBeTruthy());
  await pick(row, "Turn on");
  await waitFor(() => expect(within(row).queryByText("Off")).toBeNull());
});

test("removes one only once the owner confirms", async () => {
  const core = hubWith([daily]);
  render(<Automations core={core} />);
  await pick(await listed(daily.instruction), "Delete");
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(core.removeAutomation).not.toHaveBeenCalled();

  await pick(await listed(daily.instruction), "Delete");
  const dialog = await screen.findByRole("alertdialog");
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));

  await waitFor(() => expect(core.removeAutomation).toHaveBeenCalledWith("a1"));
  expect(await screen.findByText("No automations yet.")).toBeTruthy();
});

test("cancels a bot's wait only once the owner confirms", async () => {
  const wait: AutomationRow = {
    kind: "wait",
    bot: "ada",
    state: "waiting",
    wait: { id: "w1", at: "2027-01-02T09:00:00", note: "Check the build" },
  };
  const cancelBotWait = vi.fn(async () => {});
  render(<Automations core={hubWith([], { cancelBotWait }, [wait])} />);
  await pick(await listed("Check the build"), "Cancel the wait");
  const dialog = await screen.findByRole("alertdialog");
  expect(cancelBotWait).not.toHaveBeenCalled();
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Cancel the wait" }),
  );

  await waitFor(() => expect(cancelBotWait).toHaveBeenCalledWith("ada", "w1"));
});

const messageRow: AutomationRow = {
  kind: "message",
  bot: "ada",
  state: "off",
};

test("turns on a bot's new messages from their page", async () => {
  const setBotWaking = vi.fn(async () => {});
  render(<Automations core={hubWith([], { setBotWaking }, [messageRow])} />);
  await pick(await listed("The bot reads it and decides"), "Edit");
  expect(line("Allowed").getByText("The bot’s own permissions")).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: "Turn on" }));
  await waitFor(() => expect(save()).toHaveProperty("disabled", false));
  fireEvent.click(save());

  await waitFor(() => expect(setBotWaking).toHaveBeenCalledWith("ada", true));
});

test.each([
  ["registered", /organization/],
  ["notIsolated", /No message wakes it/],
])("does not turn on new messages of a %s bot", async (barrier, why) => {
  const setBotWaking = vi.fn(async () => {});
  render(
    <Automations
      core={hubWith([], {
        botWaking: async () => ({ barrier, on: false }),
        setBotWaking,
      })}
    />,
  );
  await openNew();
  fireEvent.click(screen.getByRole("radio", { name: "New message" }));

  expect((await screen.findByRole("alert")).textContent).toMatch(why);
  expect(save()).toHaveProperty("disabled", true);
  fireEvent.click(save());
  expect(setBotWaking).not.toHaveBeenCalled();
});

test.each([
  ["signedOut", "Sign in to garam to use this"],
  ["organization", "Organization bots take no outside requests"],
  ["unisolated", "A bot without isolation takes no outside requests"],
  ["developerMode", "No outside requests while developer mode is on"],
  ["subscription", "Outside requests need more than a subscription"],
  ["engineNotConfined", "This bot's engine takes no outside requests."],
  ["checking", "Checking."],
  ["paused", "The bot is paused"],
  ["somethingNew", "Can’t do this right now"],
])("offers no outside request to a bot: %s", async (word, words) => {
  render(
    <Automations
      core={hubWith([], {
        automationUnusable: async () => word as RequestBarrier,
      })}
    />,
  );
  await openNew();
  fireEvent.click(screen.getByRole("radio", { name: "Outside request" }));
  await screen.findByRole("status");
  fireEvent.change(job(), { target: { value: "Read it" } });

  expect(create()).toHaveProperty("disabled", true);
  fireEvent.keyDown(screen.getByRole("button", { name: "Bot" }), {
    key: "Enter",
  });
  const option = screen.getByRole("menuitemradio", { name: /Bo/ });
  expect(option.textContent).toContain(words);
  expect(option.getAttribute("aria-disabled")).toBe("true");
});

test("gives an outside request no tool, and shows its secret once", async () => {
  const hookAutomation = vi.fn(async () => ({
    address: "https://garam.sh/h/new1",
    secret: "s3cret",
  }));
  const replaceAutomationSecret = vi.fn(async () => "s3cret-2");
  const core = hubWith([], {
    hookAutomation,
    replaceAutomationSecret,
    automationTools: async () => [{ name: "list_inbox", description: "" }],
  });
  const screenOf = (
    <HeldFor account="me">
      <Automations core={core} />
    </HeldFor>
  );
  const shown = render(screenOf);
  await openNew();
  // A tool added before the kind was changed goes with it.
  fireEvent.keyDown(screen.getByRole("button", { name: "Add" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "list_inbox" }));
  fireEvent.click(screen.getByRole("radio", { name: "Outside request" }));
  expect(screen.queryByRole("button", { name: "Add" })).toBeNull();
  fireEvent.change(job(), { target: { value: "Read the request" } });
  await waitFor(() => expect(create()).toHaveProperty("disabled", false));
  fireEvent.click(create());

  expect(await screen.findByText("s3cret")).toBeTruthy();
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
  expect(screen.getByText("https://garam.sh/h/new1")).toBeTruthy();

  shown.unmount();
  render(screenOf);
  expect(
    await screen.findByRole("button", { name: "Replace secret" }),
  ).toBeTruthy();
  expect(screen.queryByText("s3cret")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Replace secret" }));
  const dialog = await screen.findByRole("alertdialog");
  expect(replaceAutomationSecret).not.toHaveBeenCalled();
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Replace secret" }),
  );
  expect(await screen.findByText("s3cret-2")).toBeTruthy();
});

test("offers to make the address of one that has none", async () => {
  const bare: Automation = {
    ...daily,
    spec: {
      ...daily.spec,
      schedule: null,
      webhook: true,
      allow: { tools: [], outputs: [] },
    },
  };
  const hookAutomation = vi.fn(async () => ({
    address: "https://garam.sh/h/a1",
    secret: "s3cret",
  }));
  render(<Automations core={hubWith([bare], { hookAutomation })} />);
  await pick(await listed(daily.instruction), "Edit");

  expect(screen.queryByRole("button", { name: "Replace secret" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Make the address" }));
  expect(await screen.findByText("https://garam.sh/h/a1")).toBeTruthy();
});

test("shows one bot's rows alone and says the stop switch holds them", async () => {
  const other: Automation = {
    ...daily,
    id: "a2",
    spec: { ...daily.spec, bot: "bo" },
    instruction: "Tidy",
  };
  const open = vi.fn();
  const counted = vi.fn();
  render(
    <StopSwitchOpener.Provider value={open}>
      <Automations
        core={hubWith([], { stopSwitch: async () => ({ on: true }) }, [
          rowOf(daily, { state: "stopped" }),
          rowOf(other),
        ])}
        bot="ada"
        counted={counted}
      />
    </StopSwitchOpener.Provider>,
  );

  const row = await listed(daily.instruction);
  expect(within(row).getByText("Stopped")).toBeTruthy();
  expect(screen.queryByText("Tidy")).toBeNull();
  expect(screen.queryByRole("switch")).toBeNull();
  expect(counted).toHaveBeenLastCalledWith(1);
  fireEvent.click(
    await screen.findByRole("button", { name: "See it in Settings" }),
  );
  expect(open).toHaveBeenCalledOnce();
});

test("is in Korean, and calls a request from outside 외부 요청", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Automations core={hubWith()} />
    </LanguageProvider>,
  );
  const button = await screen.findByRole("button", { name: "새 자동화" });
  await waitFor(() => expect(button).toHaveProperty("disabled", false));
  fireEvent.click(button);

  expect(screen.getByRole("radio", { name: "외부 요청" })).toBeTruthy();
  expect(document.body.textContent).not.toContain("바깥 요청");
});

test.each([
  ["en", [1], "Monday 9:00 AM"],
  ["en", [1, 2, 3, 4, 5], "Weekdays 9:00 AM"],
  ["en", [0, 6], "Weekends 9:00 AM"],
  ["en", [0, 1, 2, 3, 4, 5, 6], "Daily 9:00 AM"],
  ["en", [3, 1], "Mon, Wed 9:00 AM"],
  ["en", [1, 2, 3, 4, 6], "Mon, Tue, Wed, Thu, Sat 9:00 AM"],
  ["ko", [1], "월요일 오전 9:00"],
  ["ko", [1, 2, 3, 4, 5], "평일 오전 9:00"],
  ["ko", [0, 6], "주말 오전 9:00"],
  ["ko", [0, 1, 2, 3, 4, 5, 6], "매일 오전 9:00"],
  ["ko", [1, 3], "월, 수 오전 9:00"],
] as const)("says in %s the days %j as %s", async (language, days, words) => {
  localStorage.setItem("garam-desktop:language", language);
  const one = {
    ...daily,
    spec: {
      ...daily.spec,
      schedule: {
        ...daily.spec.schedule!,
        every: Every.EveryWeek,
        days: [...days],
      },
    },
  };
  render(
    <LanguageProvider
      core={{
        language: async () => language,
        setLanguage: async () => language,
      }}
    >
      <Automations core={hubWith([one])} />
    </LanguageProvider>,
  );

  const row = await listed(one.instruction);

  expect(within(row).getByText(words)).toBeTruthy();
});

test("turns on a failed automation that is off", async () => {
  const late = {
    ...daily,
    spec: { ...daily.spec, on: false },
    status: { ...status, error: "late" },
  };
  const core = hubWith([late], {
    automationRows: async () => [rowOf(late, { state: "failed" })],
  });
  render(<Automations core={core} />);
  await pick(await listed(late.instruction), "Turn on");

  await waitFor(() =>
    expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
      spec: { ...late.spec, on: true },
      instruction: late.instruction,
    }),
  );
});

test("tells the signed out to sign in for an outside request", async () => {
  render(
    <Automations
      core={hubWith([], {
        automationUnusable: async () => "signedOut" as RequestBarrier,
      })}
    />,
  );
  await openNew();
  fireEvent.click(screen.getByRole("radio", { name: "Outside request" }));

  expect((await screen.findByRole("status")).textContent).toBe(
    "Sign in to garam to use outside requests.",
  );
});

test("turns the pages of one bot's tab past its fiftieth", async () => {
  const many = Array.from({ length: 51 }, (_, i) => ({
    ...daily,
    id: `a${i}`,
    instruction: `Job ${String(i).padStart(2, "0")}`,
  }));
  render(<Automations core={hubWith(many)} bot="ada" />);
  await screen.findByText("Job 00");
  fireEvent.click(screen.getByRole("button", { name: "Next page" }));

  expect(await screen.findByText("Job 50")).toBeTruthy();
});
