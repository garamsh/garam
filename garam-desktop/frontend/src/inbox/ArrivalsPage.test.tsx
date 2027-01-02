import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { CoworkCore } from "../core/coworkCore";
import type { HubCore } from "../core/hub";
import type { Core } from "../core/place";
import { PlatformContext } from "../lib/platform";
import { inboxEn } from "./messages.inbox.en";
import { ArrivalsPage } from "./ArrivalsPage";
import type { ArrivalsCalls } from "./arrivalsPort";

const none = async () => [];
const core = {
  heldMessages: async () => [
    {
      id: "h1",
      sender: "rex",
      recipient: "kim",
      body: "the whole of the message",
      sentAt: "2027-01-01T09:00:00Z",
    },
  ],
  heldTasks: none,
  heldComments: none,
  siteAddresses: none,
  grantRequests: none,
  ownerAsks: none,
  openCards: none,
  orgCards: none,
  participants: async () => [{ id: "kim", name: "Kim", kind: "person" }],
  connectors: none,
} as unknown as HubCore;

const row = (over: object) => ({
  at: "2027-01-01T09:00:00Z",
  turn: "yours",
  reply: "none",
  preview: "read",
  read: true,
  done: false,
  edited: false,
  deleted: false,
  ...over,
});

const calls = {
  list: async () => ({
    rows: [
      row({
        id: "r1",
        kind: "task",
        link: "grn:acme/iam/task/t1",
        title: "Check the invoice",
        org: "acme",
        orgName: "Acme",
        of: { type: "move", id: "m1", move: "assign" },
      }),
      row({
        id: "r2",
        kind: "request",
        link: "pc:held_message:h1",
        title: "A message to Kim",
        of: { type: "request", id: "h1", source: "held_message" },
      }),
    ],
    yours: 2,
    orgs: [{ org: "acme", name: "Acme", state: "read" }],
  }),
  mark: async () => {},
  tasks: {
    list: async () => ({ tasks: [] }),
    task: async () => ({ task: { last: { id: "m1" } }, previews: [] }),
  },
} as unknown as ArrivalsCalls;

const company = {
  ...calls,
  list: async () => ({
    rows: [
      row({
        id: "c1",
        kind: "company",
        link: "grn:acme/iam/org-export/e1",
        title: "Acme",
        org: "acme",
        orgName: "Acme",
        from: { id: "kim", name: "Kim", bot: false, standing: "in_org" },
        turn: "none",
        of: { type: "company", id: "e1", company: "export_downloaded" },
      }),
    ],
    yours: 0,
    orgs: [{ org: "acme", name: "Acme", state: "read" }],
  }),
} as unknown as ArrivalsCalls;

function companyPage(role: () => Promise<string>) {
  const openCompanyData = vi.fn();
  const organizationRole = vi.fn(role);
  render(
    <ArrivalsPage
      core={core}
      cowork={{} as CoworkCore}
      keeper={{ organizationRole } as unknown as Core}
      openTask={() => {}}
      openPage={() => {}}
      openChat={() => {}}
      openLink={() => {}}
      openCompanyData={openCompanyData}
      calls={company}
    />,
  );
  return { openCompanyData, organizationRole, user: userEvent.setup() };
}

function page() {
  const openTask = vi.fn();
  render(
    <ArrivalsPage
      core={core}
      cowork={{} as CoworkCore}
      openTask={openTask}
      openPage={() => {}}
      openChat={() => {}}
      openLink={() => {}}
      calls={calls}
    />,
  );
  return { openTask, user: userEvent.setup() };
}

afterEach(cleanup);

describe("ArrivalsPage", () => {
  it("opens the task of a row in its organization", async () => {
    const { openTask, user } = page();
    await user.click(await screen.findByText("Check the invoice"));
    await user.click(screen.getByRole("button", { name: "Open task" }));
    expect(openTask).toHaveBeenCalledWith("acme", "t1");
  });

  it("shows the whole of what waits on this PC before a press", async () => {
    const { user } = page();
    await user.click(await screen.findByText("A message to Kim"));
    expect(await screen.findByText("the whole of the message")).toBeTruthy();
  });

  it("opens a company's data for an owner", async () => {
    const { openCompanyData, user } = companyPage(async () => "owner");
    await user.click(await screen.findByText("Downloaded the company data"));
    await user.click(
      await screen.findByRole("button", { name: "Company data" }),
    );
    expect(openCompanyData).toHaveBeenCalledWith("acme");
  });

  it.each([
    ["an administrator", async () => "admin"],
    [
      "one whose role is not read",
      async () => {
        throw new Error("unreachable");
      },
    ],
  ])("opens no company's data for %s", async (_, role) => {
    const { organizationRole, user } = companyPage(role);
    await user.click(await screen.findByText("Downloaded the company data"));
    await waitFor(() => expect(organizationRole).toHaveBeenCalledWith("acme"));
    await Promise.allSettled(
      organizationRole.mock.results.map((one) => one.value),
    );
    expect(
      screen.getByRole("heading", { name: "Downloaded the company data" }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Company data" })).toBeNull();
  });

  it("opens a thread of a bot's email in the pane, and no chat", async () => {
    const openChat = vi.fn();
    const emailThread = vi.fn(async () => ({
      known: true,
      gone: false,
      subject: "An order",
      emails: [],
      sends: [],
    }));
    const thread = "grn:acme/iam/bot/rex/email-thread/t1";
    render(
      <ArrivalsPage
        core={core}
        cowork={{} as CoworkCore}
        keeper={{ emailThread } as unknown as Core}
        openTask={() => {}}
        openPage={() => {}}
        openChat={openChat}
        openLink={() => {}}
        calls={
          {
            ...calls,
            list: async () => ({
              rows: [
                row({
                  id: "e1",
                  kind: "mail",
                  link: `${thread}#email=e1`,
                  title: "When does it arrive?",
                  turn: "none",
                  of: { type: "email", id: "e1" },
                  from: {
                    id: "",
                    name: "Minjun",
                    bot: false,
                    address: "minjun@hanbit.kr",
                  },
                }),
              ],
              yours: 0,
              orgs: [],
            }),
          } as unknown as ArrivalsCalls
        }
      />,
    );
    const line = await screen.findByRole("button", { name: /Outside/ });
    expect(line.textContent).toContain("Minjun");
    await userEvent.setup().click(line);
    expect(
      await screen.findByRole("heading", { name: "An order" }),
    ).toBeTruthy();
    expect(emailThread).toHaveBeenCalledWith("acme", "rex", "t1");
    expect(screen.queryByRole("button", { name: "Open chat" })).toBeNull();
  });

  it("opens whose email is left behind", async () => {
    const unownedEmail = vi.fn(async () => []);
    render(
      <ArrivalsPage
        core={core}
        cowork={{} as CoworkCore}
        keeper={{ unownedEmail } as unknown as Core}
        openTask={() => {}}
        openPage={() => {}}
        openChat={() => {}}
        openLink={() => {}}
        calls={
          {
            ...calls,
            list: async () => ({
              rows: [
                row({
                  id: "n1",
                  kind: "company",
                  link: "grn:acme/iam/bot/rex",
                  turn: "none",
                  org: "acme",
                  orgName: "Acme",
                  of: { type: "company", id: "n1", company: "email_unowned" },
                }),
              ],
              yours: 0,
              orgs: [],
            }),
          } as unknown as ArrivalsCalls
        }
      />,
    );
    await userEvent
      .setup()
      .click(
        await screen.findByText("A bot’s email is left with nobody to read it"),
      );
    expect(
      await screen.findByText("No bot’s email is left behind anymore."),
    ).toBeTruthy();
    expect(unownedEmail).toHaveBeenCalledWith("acme");
  });

  it("asks again where whether anyone can be written to was not answered", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const recipients = vi
      .fn(async () => ({
        offered: true,
        recipients: [],
        orgs: [],
        truncated: false,
      }))
      .mockRejectedValueOnce(new Error("unreachable"));
    render(
      <PlatformContext.Provider
        value={{ os: "darwin", botsHere: false, noBots: "" }}
      >
        <ArrivalsPage
          core={core}
          cowork={{} as CoworkCore}
          openTask={() => {}}
          openPage={() => {}}
          openChat={() => {}}
          openLink={() => {}}
          calls={
            { ...calls, direct: { recipients } } as unknown as ArrivalsCalls
          }
        />
      </PlatformContext.Provider>,
    );
    await screen.findByText("Check the invoice");
    await act(() => vi.advanceTimersByTimeAsync(5_000));
    expect(
      screen.queryAllByRole("button", { name: "New message" }),
    ).toHaveLength(1);
    vi.useRealTimers();
  });

  it.each([
    ["offers no new message", false, 0],
    ["offers a new message", true, 1],
  ])(
    "with no bot here %s where the server's messages are %s",
    async (_, offered, buttons) => {
      const recipients = vi.fn(async () => ({
        offered,
        recipients: [],
        orgs: [],
        truncated: false,
      }));
      render(
        <PlatformContext.Provider
          value={{ os: "darwin", botsHere: false, noBots: "" }}
        >
          <ArrivalsPage
            core={core}
            cowork={{} as CoworkCore}
            openTask={() => {}}
            openPage={() => {}}
            openChat={() => {}}
            openLink={() => {}}
            calls={
              { ...calls, direct: { recipients } } as unknown as ArrivalsCalls
            }
          />
        </PlatformContext.Provider>,
      );
      await screen.findByText("Check the invoice");
      await act(async () => {});
      expect(recipients).toHaveBeenCalledWith("");
      expect(
        screen.queryAllByRole("button", { name: "New message" }),
      ).toHaveLength(buttons);
    },
  );

  it("holds a title for every kind of thing that waits", () => {
    for (const source of [
      "held_message",
      "held_task",
      "held_comment",
      "grant",
      "owner_ask",
      "card",
      "org_card",
      "site_address",
      "seat",
      "handled",
      "orgs",
      "here",
    ])
      expect(inboxEn).toHaveProperty([`inbox.row.${source}`]);
  });
});
