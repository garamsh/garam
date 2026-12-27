// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { type CoworkCore, NodeType } from "../core/coworkCore";
import { Inbox } from "./Inbox";
import type { OrgMail, OrgMailPage } from "../core/orgMail";
import { stubCore } from "../testing/stubCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { type TaskCalls, taskCalls } from "../core/tasks";

afterEach(cleanup);

const bot = { id: "ada", name: "Ada", bot: true };
const me = { id: "u/sam", name: "Sam", bot: false };

const task = (over: Record<string, unknown>) =>
  ({
    page: "p",
    title: "Pick a day",
    status: "planned",
    stage: "yours",
    assignee: me,
    requestedBy: bot,
    last: { id: "m1", move: "assign", by: bot, at: "2026-12-22T09:00:00Z" },
    questions: 0,
    moves: [],
    ...over,
  }) as unknown as document.Task;

const none = { yours: 0, delivered: 0, doing: 0, waiting: 0, done: 0 };
const read = (org: string, name: string) => ({ org, name, state: "read" });
const slow = (org: string, name: string) => ({ org, name, state: "slow" });

const acme = task({
  org: "acme",
  orgName: "Acme",
  page: "a",
  title: "Acme plan",
});
const bolt = task({
  org: "bolt",
  orgName: "Bolt",
  page: "b",
  title: "Bolt plan",
});
// Given to oneself and not begun, which garam does not count.
const own = task({
  org: "bolt",
  orgName: "Bolt",
  page: "c",
  title: "My own idea",
  requestedBy: me,
});

const calls = (over: Partial<TaskCalls>): TaskCalls => ({
  ...taskCalls,
  inbox: async () => ({
    tasks: [acme, bolt, own],
    counts: { ...none, yours: 2, done: 3 },
    orgsUnread: false,
    orgs: [read("acme", "Acme"), read("bolt", "Bolt")],
  }),
  done: async () => ({ tasks: [], counts: none, orgsUnread: false }),
  notices: async () => ({ notices: [], orgsUnread: false }),
  questions: async () => [],
  reply: async () => "",
  ...over,
});

const show = (
  over: Partial<TaskCalls>,
  props: Partial<Parameters<typeof Inbox>[0]> = {},
) => {
  const cowork: CoworkCore = {
    coworkSpace: () => fakeCowork([coworkNode("Plan", NodeType.NodePage)]),
    tasks: calls(over),
  };
  return render(<Inbox core={stubCore({})} cowork={cowork} {...props} />);
};

const row = (name: RegExp) => screen.queryByRole("button", { name });
const count = () => screen.getByRole("tab", { name: /Tasks/ }).textContent;

test("narrows to one organization and counts it as garam does", async () => {
  show({});
  const chip = await screen.findByRole("button", { name: /Bolt$/ });
  expect(count()).toBe("Tasks2");

  fireEvent.click(chip);

  expect(row(/Acme plan/)).toBeNull();
  expect(row(/Bolt plan/)).not.toBeNull();
  // Every organization's done count is not one organization's.
  expect(screen.getByRole("button", { name: /Done/ }).textContent).toBe(
    "DoneShow",
  );
});

test("marks the count as partial where an organization's notices are unread", async () => {
  show({ notices: async () => ({ notices: [], orgsUnread: true }) });

  await screen.findByRole("button", { name: /Acme plan/ });

  await vi.waitFor(() => expect(count()).toBe("Tasks2+"));
});

test("lists what a garam without organization states answers, with no line about them", async () => {
  show({
    inbox: async () => ({
      tasks: [acme],
      counts: { ...none, yours: 1 },
      orgsUnread: false,
    }),
  });

  await screen.findByRole("button", { name: /Acme plan/ });

  expect(screen.queryByText(/could not be loaded/)).toBeNull();
  expect(count()).toBe("Tasks1");
});

test("tries again with the organization that was not read, and that one alone", async () => {
  const inbox = vi.fn(async () => ({
    tasks: [acme],
    counts: { ...none, yours: 1 },
    orgsUnread: false,
    orgs: [read("acme", "Acme"), slow("bolt", "Bolt")],
  }));
  const ofOrg = vi.fn(async () => {
    const orgs = [read("bolt", "Bolt")];
    return {
      tasks: {
        tasks: [bolt],
        counts: { ...none, yours: 1 },
        orgsUnread: false,
        orgs,
      },
      done: { tasks: [], counts: none, orgsUnread: false, orgs },
      notices: { notices: [], orgsUnread: false, orgs },
    };
  });
  show({ inbox, ofOrg });

  fireEvent.click(await screen.findByRole("button", { name: "Try again" }));

  expect(
    await screen.findByRole("button", { name: /Bolt plan/ }),
  ).toBeDefined();
  expect(screen.queryByText(/could not be loaded/)).toBeNull();
  expect(count()).toBe("Tasks2");
  expect(ofOrg.mock.calls.every((one) => String(one) === "bolt")).toBe(true);
});

const mail = (id: string, sentAt: string): OrgMail =>
  ({
    id,
    organization: "acme",
    organizationName: "Acme",
    senderName: "Kim",
    subject: id,
    body: "",
    sentAt,
  }) as unknown as OrgMail;

test("puts older mail in its place by time and says which organization it lacks", async () => {
  const orgMail = async (): Promise<OrgMailPage> => ({
    mail: [
      mail("Newer", "2026-12-20T09:00:00Z"),
      mail("Oldest", "2026-12-01T09:00:00Z"),
    ],
    nextPageToken: "t",
  });
  const olderOrgMail = async (): Promise<OrgMailPage> => ({
    mail: [mail("Between", "2026-12-10T09:00:00Z")],
    orgs: [slow("bolt", "Bolt")],
  });
  show({}, { orgMail, olderOrgMail });
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));

  fireEvent.click(await screen.findByRole("button", { name: "Show older" }));

  await screen.findByText("Bolt could not be loaded");
  const list = screen.getByRole("list", { name: "Notifications" });
  const subjects = within(list)
    .getAllByRole("button")
    .map((one) => /Newer|Between|Oldest/.exec(one.textContent ?? "")?.[0])
    .filter(Boolean);
  expect(subjects).toEqual(["Newer", "Between", "Oldest"]);
});

test("keeps none of one account's older mail for the next", async () => {
  const orgMail = async (): Promise<OrgMailPage> => ({
    mail: [],
    nextPageToken: "t",
  });
  const olderOrgMail = async (): Promise<OrgMailPage> => ({
    mail: [mail("Payslip", "2026-12-10T09:00:00Z")],
  });
  const view = show({}, { orgMail, olderOrgMail, account: "u/sam" });
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Show older" }));
  await screen.findByText("Payslip");

  view.rerender(
    <Inbox
      core={stubCore({})}
      orgMail={async () => ({ mail: [] })}
      account="u/kim"
    />,
  );

  expect(screen.queryByText("Payslip")).toBeNull();
});
