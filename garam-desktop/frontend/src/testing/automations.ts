import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { vi } from "vitest";

import {
  type Automation,
  type AutomationDraft,
  type AutomationRow,
  Every,
  type HubCore,
  Kind,
  type Participant,
} from "../core/hub";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";

export const who = (
  id: string,
  kind: Participant["kind"],
  name: string,
): Participant => ({ id, kind, name, role: "", look: "" });

export const people = [
  who("owner", Kind.KindPerson, "Sam"),
  who("ada", Kind.KindBot, "Ada"),
  who("bo", Kind.KindBot, "Bo"),
];

export const org = { scope: "org", senders: null, contains: null };

export const status = {
  lastFiredAt: null,
  nextAt: "2026-12-12T09:00:00",
  error: "",
  held: false,
  unchecked: false,
  restart: false,
  checkKey: false,
  address: "",
  waiting: "",
};

export const daily: Automation = {
  id: "a1",
  spec: {
    bot: "ada",
    schedule: { every: Every.EveryDay, interval: 0, at: "09:00", days: null },
    on: true,
    when: org,
    allow: { tools: ["list_inbox"], outputs: ["mail"] },
  },
  instruction: "Summarise yesterday's mail",
  status,
};

export const rowOf = (
  automation: Automation,
  over: Partial<AutomationRow> = {},
): AutomationRow => ({
  kind: automation.spec.webhook ? "request" : "time",
  bot: automation.spec.bot,
  state: automation.spec.on ? "on" : "off",
  automation,
  ...over,
});

// A hub that keeps automations as the core does, with the rows the core
// makes of them after those it is given.
export function hubWith(
  first: Automation[] = [],
  over: Partial<HubCore> = {},
  others: AutomationRow[] = [],
): HubCore {
  let all = first;
  let made = 0;
  const kept = (id: string, draft: AutomationDraft): Automation => ({
    ...draft,
    id,
    status: {
      ...status,
      nextAt: draft.spec.on ? status.nextAt : null,
      address: draft.spec.webhook ? `https://garam.sh/h/${id}` : "",
    },
  });
  return {
    ...stubHub,
    ...stubOrganization,
    ...stubRegisteredBots,
    participants: async () => people,
    automationRows: async () => [...all.map((one) => rowOf(one)), ...others],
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
}

// The row of the list whose job reads so.
export const listed = async (job: string) =>
  (await screen.findByText(job)).closest("tr")!;

// Picks what a right click on a row offers, which its ⋯ offers too.
export async function pick(row: HTMLElement, item: string) {
  fireEvent.contextMenu(row);
  fireEvent.click(await screen.findByRole("menuitem", { name: item }));
}

export async function openNew() {
  const create = await screen.findByRole("button", { name: "New automation" });
  await waitFor(() => {
    if ((create as HTMLButtonElement).disabled) throw new Error("disabled");
  });
  fireEvent.click(create);
}

export function choose(label: string, option: RegExp | string) {
  fireEvent.keyDown(screen.getByRole("button", { name: label }), {
    key: "Enter",
  });
  fireEvent.click(screen.getByRole("menuitemradio", { name: option }));
}

export const line = (label: string) =>
  within(screen.getByRole("group", { name: label }));
