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
} from "./hub";
import { translate } from "./i18n";
import { scheduleWords } from "./schedule";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";

afterEach(cleanup);

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const daily: Automation = {
  id: "a1",
  bot: "ada",
  schedule: { every: Every.EveryDay, interval: 0, at: "09:00", days: null },
  text: "Summarise yesterday's mail",
  on: true,
  lastFiredAt: "2026-12-11T09:00:00",
  nextAt: "2026-12-12T09:00:00",
};

// A hub that keeps automations as the core does: a change or a turn
// answers when it fires next, which is none while off.
function hubWith(first: Automation[], over: Partial<HubCore> = {}) {
  let all = first;
  let made = 0;
  const kept = (id: string, draft: AutomationDraft): Automation => ({
    ...draft,
    id,
    lastFiredAt: all.find((one) => one.id === id)?.lastFiredAt ?? null,
    nextAt: draft.on ? "2026-12-14T08:30:00" : null,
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
  fireEvent.change(screen.getByLabelText("Text"), {
    target: { value: "Plan the week" },
  });
  fireEvent.click(save);

  expect(core.createAutomation).toHaveBeenCalledWith({
    bot: "bo",
    schedule: {
      every: Every.EveryWeek,
      interval: 0,
      at: "08:30",
      days: [5, 1],
    },
    text: "Plan the week",
    on: true,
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
  fireEvent.change(screen.getByLabelText("Text"), {
    target: { value: "A very long text" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create automation" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save the automation: the text is longer than a message to a bot takes",
  );
  expect((screen.getByLabelText("Text") as HTMLTextAreaElement).value).toBe(
    "A very long text",
  );
});

test("shows an automation's last firing and its next one", async () => {
  render(<Automations core={hubWith([daily])} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  expect(within(row).getByText("Every day at 09:00")).toBeTruthy();
  expect(within(row).getByText(/Fri, Dec 11,? 09:00/)).toBeTruthy();
  expect(within(row).getByText(/Sat, Dec 12,? 09:00/)).toBeTruthy();
});

test("changes an automation's text and keeps the rest", async () => {
  const core = hubWith([daily]);
  render(<Automations core={core} />);
  const row = await screen.findByRole("listitem", { name: "Ada" });
  fireEvent.click(within(row).getByRole("button", { name: "Change" }));
  fireEvent.change(screen.getByLabelText("Text"), {
    target: { value: "Summarise today's mail" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
    bot: "ada",
    schedule: daily.schedule,
    text: "Summarise today's mail",
    on: true,
  });
  expect(await screen.findByText("Summarise today's mail")).toBeTruthy();
});

test("turns an automation off and on again", async () => {
  const core = hubWith([daily]);
  render(<Automations core={core} />);
  fireEvent.click(await screen.findByRole("button", { name: "Turn off" }));

  expect(core.changeAutomation).toHaveBeenCalledWith("a1", {
    bot: "ada",
    schedule: daily.schedule,
    text: daily.text,
    on: false,
  });
  const row = screen.getByRole("listitem", { name: "Ada" });
  expect(await within(row).findByText("Off")).toBeTruthy();
  expect(within(row).getByText("None while off")).toBeTruthy();

  fireEvent.click(within(row).getByRole("button", { name: "Turn on" }));
  await waitFor(() => expect(within(row).queryByText("Off")).toBeNull());
});

test("removes an automation only once the owner confirms", async () => {
  const kept: Automation = { ...daily, id: "a2", bot: "bo", text: "Tidy" };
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
  const of = (schedule: Partial<Automation["schedule"]>) =>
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
