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

import {
  Kind as MessageKind,
  State,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { Chat } from "./Chat";
import {
  type Entry,
  EventKind,
  Kind,
  type Participant,
  TaskState,
  type Thread,
} from "./hub";
import { type Bot, type Core, Fault, ListingState, SignInKind } from "./place";
import { stubCore } from "./stubCore";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { WorkspaceKind } from "./workspaceKind";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  Reflect.deleteProperty(Element.prototype, "scrollIntoView");
});

// Records each element scrolled into view, which jsdom does not do.
function recordScrolls() {
  const scrolled: Element[] = [];
  Object.defineProperty(Element.prototype, "scrollIntoView", {
    configurable: true,
    value(this: Element) {
      scrolled.push(this);
    },
  });
  return scrolled;
}

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  soul: "",
  look: "",
});

const owner = who("owner", Kind.KindPerson, "Sam");
const ada = who("ada", Kind.KindBot, "Ada");

// A Bot of the place, with a task in hand where working.
const placeBot = (name: string, working: boolean): Bot => ({
  name,
  owner: "",
  origin: Origin.OriginFile,
  revision: "1",
  role: "",
  stopped: false,
  stopping: false,
  activity: working
    ? {
        current: { summary: "Writing", startedAt: "2026-12-11T10:00:00Z" },
        finished: [],
      }
    : { finished: [] },
  available: { status: "True", reason: "Ready", since: "2026-12-11T09:00:00Z" },
  fault: Fault.NoFault,
});

const entry = (over: Partial<Entry>): Entry => ({
  id: "1",
  kind: MessageKind.KindChat,
  sender: "owner",
  recipient: "ada",
  group: "",
  body: "Hello",
  repliedTo: "",
  sentAt: "2026-12-11T10:00:00Z",
  state: State.StateSent,
  task: TaskState.$zero,
  ...over,
});

const hubOf = (over: Partial<Core>) =>
  stubCore({
    ...stubHub,
    ...stubOrganization,
    participants: async () => [ada, owner],
    ...over,
  });

test("lists the bots by name, a green dot on the one working, and opens the first", async () => {
  const bo = who("bo", Kind.KindBot, "Bo");
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        participants: async () => [ada, bo, owner],
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [placeBot("bo", true)],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />,
  );

  const list = await screen.findByRole("list", { name: "Chats" });

  expect([...list.children].map((row) => row.textContent)).toEqual([
    "Ada",
    "Bo",
  ]);
  expect(within(list).getAllByRole("img", { name: "Working" })).toHaveLength(1);
  expect(
    within(list.children[1] as HTMLElement).getByRole("img", {
      name: "Working",
    }),
  ).toBeDefined();
  expect((await screen.findByRole("heading", { level: 1 })).textContent).toBe(
    "Ada",
  );
});

test("says where the open bot runs and whether it works", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        readBot: async () => ({
          ...(await stubCore().readBot("ada")),
          settings: {
            definition: {
              role: "",
              soul: "",
              instructions: "",
              harness: "",
              model: "",
              workerModel: "",
            },
            environment: {
              internet: null,
              files: "" as never,
              size: "",
              image: "",
              runtime: "container",
              kind: WorkspaceKind.KindContainer,
            },
          },
        }),
      })}
    />,
  );

  expect(await screen.findByText("Idle · container")).toBeDefined();
});

test("finds a bot in New by name and opens a topic with it", async () => {
  const bo = who("bo", Kind.KindBot, "Bo");
  let made: Thread[] = [];
  const createThread = vi.fn(async (bot: string, title: string) => {
    made = [topic("t1", bot, title)];
    return made[0];
  });
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        participants: async () => [ada, bo, owner],
        threads: async (bot) => [
          main(bot),
          ...made.filter((one) => one.bot === bot),
        ],
        createThread,
      })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });

  fireEvent.click(screen.getByRole("button", { name: "New" }));
  fireEvent.change(screen.getByLabelText("Find a bot"), {
    target: { value: "bo" },
  });
  const found = screen.getByRole("list", { name: "Bots" });
  expect([...found.children].map((row) => row.textContent)).toEqual([
    "BoThis PC",
  ]);
  fireEvent.click(within(found).getByRole("button"));

  expect(
    await screen.findByRole("heading", { level: 1, name: "Bo · New topic" }),
  ).toBeDefined();
  expect(createThread).toHaveBeenCalledWith("bo", "New topic");
  expect(screen.queryByLabelText("Find a bot")).toBeNull();
});

const topic = (id: string, bot: string, title: string): Thread => ({
  id,
  bot,
  title,
  createdAt: "2026-12-12T09:00:00Z",
  closed: false,
});
const main = (bot: string): Thread => ({
  id: "default",
  bot,
  title: "",
  createdAt: "",
  closed: false,
});

test("lists a bot's topics under its row and keeps each conversation apart", async () => {
  const said = new Map<string, Entry[]>([
    ["default", [entry({ id: "d", body: "In the default" })]],
    ["t1", [entry({ id: "t", body: "In the trip" })]],
  ]);
  const sent: string[][] = [];
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        threads: async (bot) => [main(bot), topic("t1", bot, "Trip")],
        conversation: async (_bot, thread) =>
          said.get(thread ?? "default") ?? [],
        send: async (bot, body, thread) => {
          sent.push([bot, body, thread ?? ""]);
        },
      })}
    />,
  );
  await screen.findByText("In the default");
  const rows = screen.getByRole("list", { name: "Ada" });
  expect([...rows.children].map((row) => row.textContent)).toEqual([
    "Ada",
    "Trip",
  ]);

  fireEvent.change(screen.getByLabelText("Message to Ada"), {
    target: { value: "unsent default" },
  });
  fireEvent.click(within(rows).getByRole("button", { name: "Trip" }));

  expect(await screen.findByText("In the trip")).toBeDefined();
  expect(screen.queryByText("In the default")).toBeNull();
  expect(
    screen.getByRole("heading", { level: 1, name: "Ada · Trip" }),
  ).toBeDefined();
  const box = screen.getByLabelText("Message to Ada") as HTMLTextAreaElement;
  expect(box.value).toBe("");
  fireEvent.change(box, { target: { value: "to the trip" } });
  await act(async () => void fireEvent.keyDown(box, { key: "Enter" }));
  expect(sent).toEqual([["ada", "to the trip", "t1"]]);

  fireEvent.click(within(rows).getByRole("button", { name: "Ada" }));
  await screen.findByText("In the default");
  expect(
    (screen.getByLabelText("Message to Ada") as HTMLTextAreaElement).value,
  ).toBe("unsent default");
});

test("renames and closes a topic from the header menu", async () => {
  let list = [main("ada"), topic("t1", "ada", "Trip")];
  const renameThread = vi.fn(async (_thread: string, title: string) => {
    list = [main("ada"), topic("t1", "ada", title)];
  });
  const closeThread = vi.fn(async () => {
    list = [main("ada")];
  });
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({ threads: async () => list, renameThread, closeThread })}
    />,
  );
  const rows = await screen.findByRole("list", { name: "Ada" });
  fireEvent.click(await within(rows).findByRole("button", { name: "Trip" }));

  fireEvent.pointerDown(screen.getByLabelText("More"), { button: 0 });
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Rename topic" }),
  );
  const title = screen.getByLabelText("Topic title");
  fireEvent.change(title, { target: { value: "Busan" } });
  fireEvent.submit(title.closest("form") as HTMLFormElement);
  expect(
    await screen.findByRole("heading", { level: 1, name: "Ada · Busan" }),
  ).toBeDefined();
  expect(renameThread).toHaveBeenCalledWith("t1", "Busan");

  fireEvent.pointerDown(screen.getByLabelText("More"), { button: 0 });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Close topic" }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Ada" }),
  ).toBeDefined();
  expect(closeThread).toHaveBeenCalledWith("t1");
  expect([...rows.children].map((row) => row.textContent)).toEqual(["Ada"]);
});

test("a topic whose list can no longer be read shows the error and is never the default conversation", async () => {
  let failing = false;
  const sent: string[] = [];
  const renameThread = vi.fn(async () => {
    failing = true;
  });
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        threads: async (bot) => {
          if (failing) throw new Error("hub offline");
          return [main(bot), topic("t1", bot, "Trip")];
        },
        conversation: async (_bot, thread) => [
          entry({ id: thread ?? "d", body: `In ${thread ?? "default"}` }),
        ],
        send: async (_bot, body) => {
          sent.push(body);
        },
        renameThread,
      })}
    />,
  );
  const rows = await screen.findByRole("list", { name: "Ada" });
  fireEvent.click(await within(rows).findByRole("button", { name: "Trip" }));
  await screen.findByText("In t1");

  fireEvent.pointerDown(screen.getByLabelText("More"), { button: 0 });
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Rename topic" }),
  );
  const title = screen.getByLabelText("Topic title");
  fireEvent.change(title, { target: { value: "Busan" } });
  fireEvent.submit(title.closest("form") as HTMLFormElement);

  expect(
    await screen.findByText("Couldn’t read this topic: hub offline"),
  ).toBeDefined();
  expect(screen.queryByLabelText("Message to Ada")).toBeNull();
  expect(screen.queryByText("In default")).toBeNull();
  expect(sent).toEqual([]);
});

test("says why a topic could not be started", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        createThread: async () => {
          throw new Error("disk full");
        },
      })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  fireEvent.click(screen.getByRole("button", { name: "New" }));
  fireEvent.click(
    within(screen.getByRole("list", { name: "Bots" })).getByRole("button"),
  );

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Couldn’t start a topic with Ada: disk full",
  );
});

test("opens the bot's settings from the header", async () => {
  const botSettings = vi.fn();
  render(<Chat newBot={() => {}} botSettings={botSettings} core={hubOf({})} />);

  fireEvent.click(await screen.findByRole("button", { name: "Bot settings" }));

  expect(botSettings).toHaveBeenCalledWith("ada");
});

test("sends the draft as a mail where Mail is chosen, and names the engine", async () => {
  const send = vi.fn(async () => {});
  const sendMail = vi.fn(async () => {});
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        send,
        sendMail,
        participants: async () => [{ ...ada, harness: "claude-code" }, owner],
        engines: async () => [
          {
            id: "claude-code",
            name: "Claude Code",
            command: "claude",
            installed: true,
            signIn: { kind: SignInKind.SignInPlace, command: "" },
            hosts: null,
            models: [],
          },
        ],
      })}
    />,
  );
  expect(await screen.findByText("Claude Code")).toBeDefined();

  const chat = screen.getByRole("button", { name: "Chat" });
  expect(chat.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: "Mail" }));
  fireEvent.change(screen.getByLabelText("Mail to Ada"), {
    target: { value: "Later" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(sendMail).toHaveBeenCalledWith("ada", "Later", ""),
  );
  expect(send).not.toHaveBeenCalled();
});

test("lists the tools the bot used and the answers of other bots", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        conversationEvents: async () => [
          {
            id: "e0",
            kind: EventKind.EventWorkerStart,
            sender: "ada",
            task: "1",
            tool: "",
            body: "",
            at: "2026-12-12T09:59:00Z",
          },
          {
            id: "e1",
            kind: EventKind.EventToolUse,
            sender: "ada",
            task: "1",
            tool: "send_chat",
            body: "",
            at: "2026-12-12T10:00:00Z",
          },
          {
            id: "e2",
            kind: EventKind.EventAnswer,
            sender: "bo",
            task: "1",
            tool: "",
            body: "Done it",
            at: "2026-12-12T10:01:00Z",
          },
        ],
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));

  const list = await screen.findByRole("list", { name: "Activity" });

  expect(list.textContent).toContain("Ada started working");
  expect(list.textContent).toContain("Ada used send_chat");
  expect(list.textContent).toContain("bo: Done it");
  expect(screen.getByRole("heading", { name: "Activity" })).toBeDefined();
  expect(list.querySelectorAll("time")).toHaveLength(3);
  expect(list.querySelector("time")?.getAttribute("datetime")).toBe(
    "2026-12-12T09:59:00Z",
  );
});

test("sends a message, waits and shows the reply as it arrives", async () => {
  let said: Entry[] = [];
  const send = vi.fn(async (_bot: string, body: string) => {
    said = [entry({ body, task: TaskState.TaskGiven })];
  });
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({ send, conversation: async () => said })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));
  const box = screen.getByLabelText("Message to Ada");

  vi.useFakeTimers();
  fireEvent.change(box, { target: { value: "Hello" } });
  await act(async () => void fireEvent.keyDown(box, { key: "Enter" }));

  expect(send).toHaveBeenCalledWith("ada", "Hello", "default");
  expect(screen.getByRole("status").textContent).toBe("Waiting for Ada…");

  said = [
    entry({ task: TaskState.TaskDone }),
    entry({
      id: "2",
      sender: "ada",
      recipient: "owner",
      body: "Hi Sam",
      repliedTo: "1",
    }),
  ];
  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(screen.getByText("Hi Sam")).toBeDefined();
  expect(screen.queryByRole("status")).toBeNull();
});

test("says which message got no answer", async () => {
  const conversation = async () => [entry({ task: TaskState.TaskFailed })];
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({ conversation })}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));

  expect(await screen.findByText("Ada couldn’t answer this.")).toBeDefined();
});

test("keeps the draft of a message that was not sent", async () => {
  const send = async () => {
    throw new Error("a message is empty or longer than the daemon takes");
  };
  render(
    <Chat botSettings={() => {}} newBot={() => {}} core={hubOf({ send })} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));
  const box = screen.getByLabelText<HTMLTextAreaElement>("Message to Ada");

  fireEvent.change(box, { target: { value: "Hello" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  expect((await screen.findByRole("alert")).textContent).toContain(
    "Couldn’t send:",
  );
  expect(box.value).toBe("Hello");
});

test("keeps what was typed while a message was being sent", async () => {
  let sent = () => {};
  const send = () => new Promise<void>((resolve) => (sent = resolve));
  render(
    <Chat botSettings={() => {}} newBot={() => {}} core={hubOf({ send })} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));
  const box = screen.getByLabelText<HTMLTextAreaElement>("Message to Ada");

  fireEvent.change(box, { target: { value: "Hello" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  fireEvent.change(box, { target: { value: "And one more" } });
  await act(async () => sent());

  expect(box.value).toBe("And one more");
});

test("shows a bot's chats with other bots, which the owner only reads", async () => {
  const bo = who("bo", Kind.KindBot, "Bo");
  const conversations = vi.fn(async () => [
    {
      with: "bo",
      last: { ...entry({ sender: "bo", recipient: "ada", body: "Done" }) },
    },
    { with: "owner", last: entry({}) },
  ]);
  const conversationBetween = vi.fn(async () => [
    entry({ sender: "ada", recipient: "bo", body: "Check the report" }),
    entry({ id: "2", sender: "bo", recipient: "ada", body: "Done" }),
  ]);
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        participants: async () => [ada, bo, owner],
        conversations,
        conversationBetween,
      })}
    />,
  );
  fireEvent.keyDown(await screen.findByRole("button", { name: "More" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "With bots" }));

  const list = await screen.findByRole("list", { name: "Conversations" });
  expect(conversations).toHaveBeenCalledWith("ada");
  expect([...list.children].map((row) => row.textContent)).toEqual([
    "BoBo: Done",
  ]);

  fireEvent.click(within(list).getByRole("button"));

  const said = await screen.findByRole("list", { name: "Conversation" });
  expect(conversationBetween).toHaveBeenCalledWith("ada", "bo");
  expect(said.textContent).toBe("Ada saidCheck the reportBo saidDone");
  expect(screen.queryByRole("textbox")).toBeNull();
});

test("opens the chat a click names at its message, and at the end once another arrives", async () => {
  const scrolled = recordScrolls();
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let said = [
    entry({ body: "Plan the launch" }),
    entry({
      id: "2",
      sender: "ada",
      recipient: "owner",
      body: "Here is the plan",
      repliedTo: "1",
    }),
    entry({ id: "3", body: "Thanks" }),
  ];
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({ conversation: async () => said })}
      opened={{ participant: "ada", message: "2" }}
    />,
  );

  const marked = (await screen.findByText("Here is the plan")).closest("li");
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Ada");
  expect(marked?.getAttribute("aria-current")).toBe("true");
  expect(
    screen.getByText("Thanks").closest("li")?.getAttribute("aria-current"),
  ).toBeNull();
  // The scroll is an effect, which may run after the text shows.
  await waitFor(() => expect(scrolled.at(-1)).toBe(marked));

  said = [
    ...said,
    entry({ id: "4", sender: "ada", recipient: "owner", body: "Done" }),
  ];
  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(screen.getByText("Done")).toBeDefined();
  expect(scrolled.at(-1)?.previousElementSibling).toBe(
    screen.getByRole("list", { name: "Conversation" }),
  );
});

test("says so and lists everybody where a click names a bot not here", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({})}
      opened={{ participant: "gone", message: "9" }}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "gone is no longer here. Choose another bot from the list.",
  );
  expect(screen.getByRole("list", { name: "Chats" })).toBeDefined();
});

const bo = who("bo", Kind.KindBot, "Bo");
const two = { participants: async () => [ada, bo, owner] };

test("says what could not be read about one bot and keeps the others", async () => {
  const readBot = async (name: string) => {
    if (name === "ada") throw new Error("daemon down");
    return await stubCore().readBot(name);
  };
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({ ...two, readBot })}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read where the bots run: daemon down",
  );
  fireEvent.click(screen.getByRole("button", { name: "Bo" }));
  expect(await screen.findByText("Idle · This PC")).toBeDefined();
});

test("says the engines could not be read", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        engines: async () => {
          throw new Error("no catalog");
        },
      })}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read which engines there are: no catalog",
  );
});

test("shows no Idle where the place could not say which bots work", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        listBots: async () => {
          throw new Error("service down");
        },
      })}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read which bots are working: service down",
  );
  expect(await screen.findByText("This PC")).toBeDefined();
  expect(screen.queryByText(/Idle/)).toBeNull();
});

test("says a mail was sent, or why not", async () => {
  let fail = false;
  const sendMail = async () => {
    if (fail) throw new Error("over the limit");
  };
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({ sendMail })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  fireEvent.click(screen.getByRole("button", { name: "Mail" }));
  const box = () => screen.getByLabelText("Mail to Ada");

  fireEvent.change(box(), { target: { value: "One" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect((await screen.findByRole("status")).textContent).toBe("Mail sent");

  fail = true;
  fireEvent.change(box(), { target: { value: "Two" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t send: over the limit",
  );
  expect(screen.queryByRole("status")).toBeNull();
});

test("keeps a draft per conversation and follows the bot chosen", async () => {
  render(
    <Chat
      botSettings={() => {}}
      newBot={() => {}}
      core={hubOf({
        ...two,
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [placeBot("bo", true)],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />,
  );
  fireEvent.change(await screen.findByLabelText("Message to Ada"), {
    target: { value: "For Ada" },
  });
  expect(await screen.findByText("Idle · This PC")).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: /^Bo(Working)?$/ }));

  expect(
    await screen.findByRole("heading", { level: 1, name: "Bo" }),
  ).toBeDefined();
  expect(screen.getByText("Working · This PC")).toBeDefined();
  expect(
    screen.getByLabelText<HTMLTextAreaElement>("Message to Bo").value,
  ).toBe("");

  fireEvent.click(screen.getByRole("button", { name: "Ada" }));

  expect(
    (await screen.findByLabelText<HTMLTextAreaElement>("Message to Ada")).value,
  ).toBe("For Ada");
});

test("says no bot matches what New was asked for", async () => {
  render(<Chat botSettings={() => {}} newBot={() => {}} core={hubOf({})} />);
  await screen.findByRole("heading", { level: 1, name: "Ada" });

  fireEvent.click(screen.getByRole("button", { name: "New" }));
  fireEvent.change(screen.getByLabelText("Find a bot"), {
    target: { value: "zzz" },
  });

  expect(screen.getByText("No bot matches")).toBeDefined();
});
