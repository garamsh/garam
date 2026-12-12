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
  Kind as MessageKind,
  RequestState,
  State,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Action } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/permission";
import {
  type GrantRequest,
  type HubCore,
  Kind,
  type Mail,
  type Participant,
  type Sent,
  TaskState,
} from "./hub";
import { HubSettings } from "./HubSettings";
import { Inbox } from "./Inbox";
import { stubCore } from "./stubCore";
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

const hubOf = (over: Partial<HubCore>): HubCore => ({
  ...stubHub,
  ...stubOrganization,
  ...stubRegisteredBots,
  participants: async () => [
    who("owner", Kind.KindPerson, "Sam"),
    who("ada", Kind.KindBot, "Ada"),
    who("bo", Kind.KindBot, "Bo"),
  ],
  ...over,
});

const chatOf = (over: Partial<HubCore>) => stubCore({ ...hubOf({}), ...over });

const mail = (over: Partial<Mail>): Mail => ({
  id: "m1",
  kind: MessageKind.KindMail,
  sender: "ada",
  recipient: "owner",
  group: "",
  body: "The report is ready",
  repliedTo: "",
  sentAt: "2026-12-11T10:00:00Z",
  state: State.StateSent,
  read: false,
  ...over,
});

const held: Sent = {
  id: "h1",
  kind: MessageKind.KindChat,
  sender: "ada",
  recipient: "bo",
  group: "",
  body: "<img src=x> Can you check this?",
  repliedTo: "",
  sentAt: "2026-12-11T10:00:00Z",
  state: State.StateHeld,
};

const request: GrantRequest = {
  id: "r1",
  principal: "ada",
  action: Action.ActionToolCall,
  state: RequestState.RequestOpen,
  askedAt: "2026-12-11T10:00:00Z",
  resource: "calendar",
};

const refusal = async () => {
  throw new Error("denied: over the wake chain's");
};

test("lists mail, marks one read as it opens and replies to it", async () => {
  let all = [
    mail({ id: "m0", body: "Earlier", read: true }),
    mail({ id: "m1" }),
  ];
  const markRead = vi.fn(async () => {
    all = all.map((one) => ({ ...one, read: true }));
  });
  const sendMail = vi.fn(async () => {});
  render(
    <Inbox core={chatOf({ inbox: async () => all, markRead, sendMail })} />,
  );
  const list = await screen.findByRole("list", { name: "Mail list" });
  expect(within(list).getAllByText("Unread")).toHaveLength(1);

  fireEvent.click(
    within(list).getByRole("button", { name: /The report is ready/ }),
  );

  expect(markRead).toHaveBeenCalledWith("m1");
  await waitFor(() => expect(screen.queryByText("Unread")).toBeNull());
  fireEvent.click(screen.getByRole("button", { name: "Reply" }));
  fireEvent.change(screen.getByLabelText("Reply to Ada"), {
    target: { value: "Thanks" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send mail" }));
  expect(await screen.findByText("Mail sent")).toBeDefined();
  expect(sendMail).toHaveBeenCalledWith("ada", "Thanks", "m1");
});

test("says why a mail was not marked read", async () => {
  render(
    <Inbox
      core={chatOf({ inbox: async () => [mail({})], markRead: refusal })}
    />,
  );

  fireEvent.click(
    await screen.findByRole("button", { name: /The report is ready/ }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t mark the mail read: denied: over the wake chain's",
  );
});

test("shows a bot's mailbox read-only and records nothing as read", async () => {
  const inbox = vi.fn(async (who: string) =>
    who === "ada"
      ? [mail({ sender: "bo", recipient: "ada", body: "Lunch?" })]
      : [],
  );
  const markRead = vi.fn(async () => {});
  render(<Inbox core={chatOf({ inbox, markRead })} />);

  fireEvent.change(await screen.findByLabelText("Mailbox"), {
    target: { value: "ada" },
  });

  fireEvent.click(await screen.findByRole("button", { name: /Lunch\?/ }));
  expect(inbox).toHaveBeenCalledWith("ada");
  expect(markRead).not.toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "Reply" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Needs you" })).toBeNull();
});

test("filters the list to what needs the owner", async () => {
  render(
    <Inbox
      core={chatOf({
        inbox: async () => [mail({ read: true })],
        heldMessages: async () => [held],
      })}
    />,
  );
  await screen.findByRole("button", { name: /The report is ready/ });

  fireEvent.click(screen.getByRole("button", { name: "Needs you" }));

  expect(
    screen.queryByRole("button", { name: /The report is ready/ }),
  ).toBeNull();
  expect(
    screen.getByRole("button", { name: /wants to message Bo/ }),
  ).toBeDefined();
  expect(
    screen
      .getByRole("button", { name: "Needs you" })
      .getAttribute("aria-pressed"),
  ).toBe("true");
});

const openHeld = async () =>
  fireEvent.click(
    await screen.findByRole("button", { name: /wants to message Bo/ }),
  );

test("shows a held mail as text and allows or denies it", async () => {
  const approveMessage = vi.fn(async () => {});
  const refuseMessage = vi.fn(async () => {});
  render(
    <Inbox
      core={chatOf({
        heldMessages: async () => [held],
        approveMessage,
        refuseMessage,
      })}
    />,
  );
  await openHeld();
  const opened = screen.getByRole("region", { name: "Opened mail" });
  expect(opened.textContent).toContain("Ada wants to message Bo");
  expect(opened.textContent).toContain(held.body);
  expect(opened.textContent).toContain("No rule allows this mail.");
  expect(opened.querySelector("img")).toBeNull();

  fireEvent.click(within(opened).getByRole("button", { name: "Allow once" }));
  await waitFor(() => expect(approveMessage).toHaveBeenCalledWith("h1", false));

  fireEvent.click(screen.getByRole("button", { name: "Deny" }));
  await waitFor(() => expect(refuseMessage).toHaveBeenCalledWith("h1"));
});

test("leaves a held mail waiting without asking the core", async () => {
  const approveMessage = vi.fn(async () => {});
  const refuseMessage = vi.fn(async () => {});
  render(
    <Inbox
      core={hubOf({
        heldMessages: async () => [held],
        approveMessage,
        refuseMessage,
      })}
    />,
  );
  await openHeld();
  fireEvent.click(screen.getByRole("button", { name: "Leave it" }));

  expect(screen.queryByText("No rule allows this mail.")).toBeNull();
  expect(
    screen.getByRole("button", { name: /wants to message Bo/ }),
  ).toBeDefined();
  expect(approveMessage).not.toHaveBeenCalled();
  expect(refuseMessage).not.toHaveBeenCalled();
});

test("shows the conversation a held mail belongs to", async () => {
  const conversationBetween = vi.fn(async () => [
    {
      id: "c1",
      kind: MessageKind.KindChat,
      sender: "bo",
      recipient: "ada",
      group: "",
      body: "What do you need?",
      repliedTo: "",
      sentAt: "2026-12-11T09:00:00Z",
      state: State.StateSent,
      task: TaskState.TaskDone,
    },
  ]);
  render(
    <Inbox
      core={chatOf({ heldMessages: async () => [held], conversationBetween })}
    />,
  );
  await openHeld();
  const opened = screen.getByRole("region", { name: "Opened mail" });
  expect(within(opened).queryByRole("list")).toBeNull();

  fireEvent.click(within(opened).getByRole("button", { name: "Conversation" }));

  const said = await within(opened).findByRole("list", {
    name: "Conversation",
  });
  expect(conversationBetween).toHaveBeenCalledWith("ada", "bo");
  expect(said.textContent).toBe("Bo saidWhat do you need?");
});

test("says who asks for what and grants or refuses it", async () => {
  const approveGrantRequest = vi.fn(async () => {});
  const refuseGrantRequest = vi.fn(async () => {});
  render(
    <Inbox
      core={chatOf({
        grantRequests: async () => [request],
        connectors: async () => [
          {
            id: "calendar",
            name: "Calendar",
            serverUrl: "https://calendar.example/mcp",
            keyringRef: "",
            provider: "",
            bots: [],
          },
        ],
        approveGrantRequest,
        refuseGrantRequest,
      })}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", {
      name: /Ada asks to use the connector Calendar/,
    }),
  );
  const card = screen.getByRole("region", { name: "Opened mail" });

  for (const name of ["Grant", "Refuse"]) {
    const button = within(card).getByRole<HTMLButtonElement>("button", {
      name,
    });
    await waitFor(() => expect(button.disabled).toBe(false));
    fireEvent.click(button);
  }

  expect(approveGrantRequest).toHaveBeenCalledWith("r1");
  expect(refuseGrantRequest).toHaveBeenCalledWith("r1");
});

test("takes a held mail off the list once it is allowed or denied", async () => {
  for (const [name, call] of [
    ["Allow once", "approveMessage"],
    ["Deny", "refuseMessage"],
  ] as const) {
    let waiting = [held];
    const answer = vi.fn(async () => {
      waiting = [];
    });
    render(
      <Inbox
        core={hubOf({ heldMessages: async () => waiting, [call]: answer })}
      />,
    );
    await openHeld();
    fireEvent.click(screen.getByRole("button", { name }));

    await waitFor(() => expect(answer).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(screen.queryByText(/wants to message Bo/)).toBeNull(),
    );
    expect(screen.queryByText("No rule allows this mail.")).toBeNull();
    cleanup();
  }
});

test("says why a held mail was not denied and keeps it", async () => {
  render(
    <Inbox
      core={hubOf({ heldMessages: async () => [held], refuseMessage: refusal })}
    />,
  );
  await openHeld();
  fireEvent.click(screen.getByRole("button", { name: "Deny" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t deny the mail: denied: over the wake chain's",
  );
  expect(screen.getByText("No rule allows this mail.")).toBeDefined();
  expect(
    screen.getByRole<HTMLButtonElement>("button", { name: "Deny" }).disabled,
  ).toBe(false);
});

test("moves focus into an opened mail", async () => {
  render(<Inbox core={hubOf({ inbox: async () => [mail({ read: true })] })} />);
  const row = await screen.findByRole("button", {
    name: /The report is ready/,
  });
  fireEvent.click(row);

  const pane = screen.getByRole("region", { name: "Opened mail" });
  await waitFor(() => expect(document.activeElement).toBe(pane));
});

test("clears the alert about a mail not marked read once another opens", async () => {
  let fail = true;
  const all = [
    mail({ id: "m0", body: "Earlier", read: true }),
    mail({ id: "m1" }),
  ];
  render(
    <Inbox
      core={hubOf({
        inbox: async () => all,
        markRead: async () => {
          if (fail) throw new Error("locked");
        },
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /The report/ }));
  expect((await screen.findByRole("alert")).textContent).toContain("locked");

  fail = false;
  fireEvent.click(screen.getByRole("button", { name: /Earlier/ }));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
});

test("says why a held mail was not allowed", async () => {
  render(
    <Inbox
      core={chatOf({
        heldMessages: async () => [held],
        approveMessage: refusal,
      })}
    />,
  );
  await openHeld();
  fireEvent.click(screen.getByRole("button", { name: "Allow once" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t allow the mail: denied: over the wake chain's",
  );
});

test("says why the inbox or the held mail could not be read", async () => {
  render(
    <Inbox
      core={hubOf({
        inbox: async () => {
          throw new Error("core is down");
        },
        heldMessages: async () => {
          throw new Error("held is down");
        },
      })}
    />,
  );
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the inbox: core is down",
  );
});

test("draws a bot sender with its avatar", async () => {
  const { container } = render(
    <Inbox core={hubOf({ inbox: async () => [mail({})] })} />,
  );
  await screen.findByRole("button", { name: /Ada/ });
  expect(container.querySelector("li svg, li img, li canvas")).not.toBeNull();
});

test("changes the bot-to-bot switch and the limits", async () => {
  const setSettings = vi.fn(async () => {});
  render(<HubSettings core={chatOf({ setSettings })} />);

  fireEvent.click(await screen.findByLabelText("Bots may message each other"));
  const change = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } });
  change("Mails a sender may send in an hour", "5");
  change("Deepest wake of a chain", "2");
  change("Wakes a chain may hold", "");
  const save = screen.getByRole<HTMLButtonElement>("button", { name: "Save" });
  expect(save.disabled).toBe(true);
  change("Wakes a chain may hold", "0");
  fireEvent.click(save);

  expect(await screen.findByText("Saved")).toBeDefined();
  expect(setSettings).toHaveBeenCalledWith({
    botToBot: false,
    mailsPerHour: 5,
    wakeDepth: 2,
    wakes: 0,
  });
});

test("says why the settings were not kept", async () => {
  render(<HubSettings core={chatOf({ setSettings: refusal })} />);

  fireEvent.click(await screen.findByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save the settings: denied: over the wake chain's",
  );
});

test("allows the two of a held mail for good", async () => {
  const approveMessage = vi.fn(async () => {});
  render(
    <Inbox
      core={chatOf({ heldMessages: async () => [held], approveMessage })}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", { name: /wants to message Bo/ }),
  );

  fireEvent.click(
    screen.getByRole("button", { name: "Always allow these two" }),
  );

  await waitFor(() => expect(approveMessage).toHaveBeenCalledWith("h1", true));
});

test("shows a bot's whole mailbox again after Needs you was chosen", async () => {
  const inbox = vi.fn(async (who: string) =>
    who === "ada"
      ? [mail({ sender: "bo", recipient: "ada", body: "Lunch?" })]
      : [mail({ read: true })],
  );
  render(<Inbox core={chatOf({ inbox, heldMessages: async () => [held] })} />);
  await screen.findByRole("button", { name: /The report is ready/ });
  fireEvent.click(screen.getByRole("button", { name: "Needs you" }));

  fireEvent.change(screen.getByLabelText("Mailbox"), {
    target: { value: "ada" },
  });

  expect(await screen.findByRole("button", { name: /Lunch\?/ })).toBeDefined();
  expect(
    screen.getByRole("button", { name: "All" }).getAttribute("aria-pressed"),
  ).toBe("true");
});

test("shows the organization of a mail as a chip, once it is one this PC joined", async () => {
  render(
    <Inbox
      core={chatOf({
        inbox: async () => [
          mail({ id: "m1" }),
          mail({ id: "m2", body: "Other" }),
        ],
        mailOrganizations: async () => [
          { item: "m1", organization: "o1" },
          { item: "m2", organization: "gone" },
        ],
      })}
      organizations={new Map([["o1", "Acme"]])}
    />,
  );
  const list = await screen.findByRole("list", { name: "Mail list" });
  await waitFor(() => expect(within(list).getByText("Acme")).toBeTruthy());
  expect(within(list).getAllByText("Acme")).toHaveLength(1);
  expect(within(list).queryByText("gone")).toBeNull();
});
