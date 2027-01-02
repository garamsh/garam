import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import { DaemonAnsweredContext } from "../lib/useDaemonRead";
import {
  Kind as MessageKind,
  State,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import type { Listing } from "../core/place";
import { HelpOpener } from "../lib/help";
import { Chat } from "./Chat";
import { AccountsProvider } from "../auth/SignIns";
import { useUnreadChats } from "../inbox/waiting";
import { TASK_WAIT, type TaskCalls, taskCalls } from "../core/tasks";
import {
  type Entry,
  EventKind,
  type HubWorker,
  Kind,
  type Participant,
  type Secret,
  SecretKind,
  SecretProvider,
  TaskState,
} from "../core/hub";
import {
  type Bot,
  type Core,
  AccountsState,
  Fault,
  ListingState,
  LoginState,
  Advice,
  SignInKind,
} from "../core/place";
import { stubCore } from "../testing/stubCore";
import { botSettings, catalog } from "../testing/stubSettings";
import { fakeCowork } from "../testing/stubCowork";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";

// What a chat asks of the tasks, where a test makes one.
const work = vi.hoisted(() => ({
  create: undefined as unknown as ReturnType<typeof vi.fn>,
}));
vi.mock("../core/workTasks", () => ({
  workTaskCalls: {
    fromChat: async () => [],
    create: (...args: unknown[]) => Reflect.apply(work.create, null, args),
  },
}));

afterEach(() => {
  cleanup();
  forgetHeld();
  vi.useRealTimers();
  vi.unstubAllGlobals();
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
  look: "",
});

const owner = who("owner", Kind.KindPerson, "Sam");
const ada = who("ada", Kind.KindBot, "Ada");

// The line under the open chat's name, whose parts are separate spans.
// The head of the open chat: the face with its status, the name and
// whose the chat is.
const head = async (name: string) =>
  (await screen.findByRole("heading", { level: 1, name })).closest("header")!;
// What the status dot on the face in the head says, once it is drawn.
const standing = async (name: string, status: string) =>
  within(await head(name)).findByRole("img", { name: status });

// A Bot of the place, with a task in hand where working.
const placeBot = (name: string, working: boolean): Bot => ({
  name,
  owner: "",
  origin: Origin.OriginFile,
  revision: "1",
  role: "",
  harness: "claude-code",
  model: "",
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
  Card: "",
  sentAt: "2026-12-11T10:00:00Z",
  state: State.StateSent,
  task: TaskState.$zero,
  ...over,
});

// The place lists every bot among the participants, as it does each one
// that is not deleted, unless a test says what it lists.
const hubOf = (over: Partial<Core>) => {
  const participants = over.participants ?? (async () => [ada, owner]);
  return stubCore({
    ...stubHub,
    ...stubOrganization,
    ...stubRegisteredBots,
    listBots: async () => ({
      state: ListingState.ListingRead,
      bots: (await participants())
        .filter((one) => one.kind === Kind.KindBot)
        // Of which nothing is reported, so no row says how it stands.
        .map((one) => ({ ...placeBot(one.id, false), available: undefined })),
      detail: "",
      user: "",
      daemonOlder: false,
    }),
    ...over,
    participants,
  });
};

// What the owner has said with each of the bots, the latest first.
const said = (...ids: string[]) =>
  vi.fn(async (who: string) =>
    who === "owner"
      ? ids.map((id) => ({
          with: id,
          unread: 0,
          name: "",
          title: "",
          archived: false,
          last: entry({
            id: `last-${id}`,
            sender: id,
            recipient: "owner",
            body: `Hi from ${id}`,
          }),
        }))
      : [],
  );

test("lists the bots by name, marks the one with something unread, and opens the first", async () => {
  const bo = who("bo", Kind.KindBot, "Bo");
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        participants: async () => [ada, bo, owner],
        conversations: async () =>
          (await said("ada", "bo")("owner")).map((one) => ({
            ...one,
            unread: 2,
          })),
      })}
    />,
  );

  const list = await screen.findByRole("list", { name: "Chats" });

  // A row is the name, when it was said and whose it is, with a mark on a
  // chat not open.
  await waitFor(() => expect(list.children).toHaveLength(2));
  // The chat opens after the rows are first drawn.
  await waitFor(() =>
    expect(list.children[0].textContent).toMatch(/^Ada(?!.*unread).*My bot$/),
  );
  expect(list.children[1].textContent).toMatch(/^Bo2 unread.*My bot$/);
  expect((await screen.findByRole("heading", { level: 1 })).textContent).toBe(
    "Ada",
  );
});

test("holds the place of the chats and the conversation while they are read, and says once that nothing was said", async () => {
  let answer: ((entries: Entry[]) => void) | undefined;
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        conversations: () => new Promise(() => {}),
        conversation: () => new Promise(() => {}),
      })}
    />,
  );

  const list = screen.getByRole("navigation", { name: "Chat list" });
  expect(within(list).getByRole("status").getAttribute("aria-busy")).toBe(
    "true",
  );
  cleanup();

  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        conversations: said(),
        conversation: () =>
          new Promise((resolve) => {
            answer = resolve;
          }),
      })}
    />,
  );
  await screen.findByRole("heading", { name: "Ada" });
  expect(
    screen.getByRole("status", { hidden: true }).getAttribute("aria-busy"),
  ).toBe("true");
  // The heading stands a moment before the messages are asked for.
  await waitFor(() => expect(answer).toBeDefined());
  await act(async () => answer?.([]));
  expect(screen.queryByRole("status")).toBeNull();
  expect(screen.getByText("Nothing said yet.")).toBeTruthy();
  expect(screen.queryByText(/Write to Ada/)).toBeNull();
});

test("says whose the open bot is and how it stands under its name", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [placeBot("ada", false)],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />,
  );

  expect(await standing("Ada", "Online")).toBeDefined();
  expect(within(await head("Ada")).getByText("My bot")).toBeDefined();
});

// A profile that names whose it is and can quote and close.
const profileOf = (
  bot: { id: string; cluster?: { instanceName: string } },
  close: () => void,
  quote: (words: string) => void,
) => (
  <aside aria-label={`Profile ${bot.id}`}>
    {bot.cluster?.instanceName}
    <button type="button" onClick={() => quote("Reviewing PR #412")}>
      Quote
    </button>
    <button type="button" onClick={close}>
      Close
    </button>
  </aside>
);

test("says a refused key cannot be used, and leads to the bot's settings to change it", async () => {
  const conversation = async () => [
    entry({ task: TaskState.TaskFailed, reason: "keyRefused" }),
  ];
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => <p>The bot’s engine</p>}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ conversation })}
    />,
  );

  expect(await screen.findByText("This key can’t be used.")).toBeDefined();
  expect(screen.queryByText("Ada couldn’t answer this.")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Change the key" }));

  expect(await screen.findByText("The bot’s engine")).toBeDefined();
});

test("the bot's name opens its profile beside the chat, which quotes into the box and closes", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      newBot={() => {}}
      signInToClaude={() => {}}
      profile={profileOf}
      core={hubOf({})}
    />,
  );

  const name = within(
    await screen.findByRole("heading", { level: 1, name: "Ada" }),
  ).getByRole("button");
  expect(name.getAttribute("aria-expanded")).toBe("false");
  expect(
    screen.queryByRole("complementary", { name: "Profile ada" }),
  ).toBeNull();
  fireEvent.click(name);

  const profile = screen.getByRole("complementary", { name: "Profile ada" });
  expect(name.getAttribute("aria-expanded")).toBe("true");
  fireEvent.click(within(profile).getByRole("button", { name: "Quote" }));
  expect(
    screen.getByRole<HTMLTextAreaElement>("textbox", {
      name: "Message to Ada",
    }).value,
  ).toBe("> Reviewing PR #412\n\n");

  fireEvent.click(within(profile).getByRole("button", { name: "Close" }));
  expect(
    screen.queryByRole("complementary", { name: "Profile ada" }),
  ).toBeNull();
});

test("the head's panel button opens what was made in the chat, and the settings in its place", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      newBot={() => {}}
      signInToClaude={() => {}}
      profile={profileOf}
      core={hubOf({})}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  const toggle = screen.getByRole("button", { name: "This chat" });
  expect(toggle.getAttribute("aria-expanded")).toBe("false");
  fireEvent.click(toggle);

  const panel = screen.getByRole("complementary", { name: "This chat" });
  fireEvent.click(
    within(panel).getByRole("button", { name: "Settings of Ada" }),
  );
  expect(
    screen.getByRole("complementary", { name: "Profile ada" }),
  ).toBeDefined();
  expect(toggle.getAttribute("aria-expanded")).toBe("true");

  fireEvent.click(toggle);
  expect(screen.queryByRole("complementary")).toBeNull();
});

test("sends the draft as a chat, with no other way, and names the AI it runs on", async () => {
  const send = vi.fn(async () => {});
  const sendMail = vi.fn(async () => {});
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        send,
        sendMail,
        listBots: async () => ({
          ...(await stubCore().listBots()),
          bots: [{ ...placeBot("ada", false), model: "claude-opus-5-5" }],
        }),
        participants: async () => [{ ...ada, harness: "claude-code" }, owner],
        engines: async () => [
          {
            id: "claude-code",
            name: "Claude Code",
            company: "Anthropic",
            command: "claude",
            installed: true,
            signIn: { kind: SignInKind.SignInPlace, command: "" },
            hosts: null,
            models: [{ id: "claude-opus-5-5", name: "Opus 5.5" }],
            keylessKnown: false,
            fetched: false,
            unfetchable: false,
            missing: [],
            elsewhere: false,
            advice: Advice.AdviceNone,
          },
        ],
      })}
    />,
  );
  expect(await screen.findByText("Claude Opus 5.5")).toBeDefined();
  await screen.findByRole("heading", { level: 1, name: "Ada" });

  expect(screen.queryByRole("button", { name: "Mail" })).toBeNull();
  fireEvent.change(screen.getByLabelText("Message to Ada"), {
    target: { value: "Later" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() => expect(send).toHaveBeenCalledWith("ada", "Later"));
  expect(sendMail).not.toHaveBeenCalled();
});

test("sends nothing to a bot on a model its key does not allow, until one is chosen", async () => {
  const send = vi.fn(async () => {});
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        send,
        conversations: said(),
        listBots: async () => ({
          ...(await stubCore().listBots()),
          bots: [placeBot("ada", false)],
        }),
        readBot: async () => {
          const bot = botSettings("claude-code");
          return {
            ...bot,
            settings: {
              ...bot.settings,
              definition: {
                ...bot.settings.definition,
                model: "claude-opus-5-5",
              },
            },
          };
        },
        engines: async () => catalog,
        secrets: async () => [
          {
            id: "claude",
            name: "Claude key",
            kind: SecretKind.KindModel,
            provider: SecretProvider.ProviderAnthropic,
            allowedModels: ["claude-sonnet-5-5", "claude-haiku-5-5"],
            limits: { tokensPerDay: 0 },
            sites: [],
            uses: [{ bot: "ada", usage: [], spent: false }],
            unread: false,
          },
        ],
      })}
    />,
  );
  const box = await screen.findByRole("textbox");
  fireEvent.change(box, { target: { value: "hi" } });
  const button = screen.getByRole("button", { name: "Send" });

  await waitFor(() =>
    expect(button.getAttribute("aria-disabled")).toBe("true"),
  );
  fireEvent.keyDown(box, { key: "Enter" });

  expect(send).not.toHaveBeenCalled();
});

test("folds what a bot did for a message above its answer", async () => {
  const event = (id: string, kind: EventKind, over: object) => ({
    id,
    kind,
    sender: "ada",
    task: "1",
    tool: "",
    body: "",
    at: "2026-12-11T10:00:00Z",
    ...over,
  });
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        conversation: async () => [
          entry({ task: TaskState.TaskDone }),
          entry({
            id: "2",
            sender: "ada",
            recipient: "owner",
            body: "Here",
            repliedTo: "1",
            Card: "",
            sentAt: "2026-12-11T10:01:05Z",
          }),
        ],
        conversationEvents: async () => [
          event("e0", EventKind.EventWorkerStart, {}),
          event("e1", EventKind.EventToolUse, { tool: "send_chat" }),
          event("e2", EventKind.EventAnswer, { sender: "bo", body: "Done it" }),
        ],
      })}
    />,
  );

  const line = await screen.findByText("Worked 1 min 5 sec");
  const list = within(line.closest("details")!).getByRole("list", {
    name: "Activity",
    hidden: true,
  });

  expect(list.textContent).toContain("Used send_chat");
  expect(list.textContent).toContain("bo: Done it");
  expect(list.querySelectorAll("time")).toHaveLength(2);
});

test("sends a message, waits and shows the reply as it arrives", async () => {
  let said: Entry[] = [];
  const send = vi.fn(async (_bot: string, body: string) => {
    said = [entry({ body, task: TaskState.TaskGiven })];
  });
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ send, conversation: async () => said })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  const box = screen.getByLabelText("Message to Ada");

  vi.useFakeTimers();
  fireEvent.change(box, { target: { value: "Hello" } });
  await act(async () => void fireEvent.keyDown(box, { key: "Enter" }));

  expect(send).toHaveBeenCalledWith("ada", "Hello");
  expect(screen.getByRole("status").textContent).toBe("Waiting for Ada…");

  said = [
    entry({ task: TaskState.TaskDone }),
    entry({
      id: "2",
      sender: "ada",
      recipient: "owner",
      body: "Hi Sam",
      repliedTo: "1",
      Card: "",
    }),
  ];
  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(screen.getByText("Hi Sam")).toBeDefined();
  expect(screen.queryByRole("status")).toBeNull();
});

test("an Enter that ends an input method's composition sends nothing", async () => {
  const send = vi.fn(async (_bot: string, _body: string) => {});
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ send })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  const box = screen.getByLabelText("Message to Ada");
  fireEvent.change(box, { target: { value: "안녕" } });

  // Chrome and WebKit mark it differently: one by isComposing, the
  // other by keyCode 229 alone.
  fireEvent.keyDown(box, { key: "Enter", isComposing: true });
  fireEvent.keyDown(box, { key: "Enter", keyCode: 229 });

  expect(send).not.toHaveBeenCalled();

  // The same box sends on an Enter typed outside a composition.
  await act(async () => void fireEvent.keyDown(box, { key: "Enter" }));
  expect(send).toHaveBeenCalledWith("ada", "안녕");
});

test("says which message got no answer", async () => {
  const conversation = async () => [entry({ task: TaskState.TaskFailed })];
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ conversation })}
    />,
  );

  await screen.findByRole("heading", { level: 1, name: "Ada" });

  expect(await screen.findByText("Ada couldn’t answer this.")).toBeDefined();
});

test("keeps the draft of a message that was not sent", async () => {
  const send = async () => {
    throw new Error("a message is empty or longer than the daemon takes");
  };
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ send })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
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
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ send })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  const box = screen.getByLabelText<HTMLTextAreaElement>("Message to Ada");

  fireEvent.change(box, { target: { value: "Hello" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  fireEvent.change(box, { target: { value: "And one more" } });
  await act(async () => sent());

  expect(box.value).toBe("And one more");
});

test("offers no list of a bot's chats: a bot has one chat", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });

  expect(screen.queryByRole("button", { name: "More" })).toBeNull();
  expect(screen.queryByRole("menuitem", { name: "With bots" })).toBeNull();
  expect(screen.queryByRole("list", { name: "Conversations" })).toBeNull();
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
      Card: "",
    }),
    entry({ id: "3", body: "Thanks" }),
  ];
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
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

test("says so where a click names a bot not here", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
      opened={{ participant: "gone", message: "9" }}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "gone is no longer here.",
  );
});

const bo = who("bo", Kind.KindBot, "Bo");
const two = {
  participants: async () => [ada, bo, owner],
  conversations: said("ada", "bo"),
};

test("says what could not be read about one bot and keeps the others", async () => {
  const readBot = async (name: string) => {
    if (name === "ada") throw new Error("daemon down");
    return await stubCore().readBot(name);
  };
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ ...two, readBot })}
    />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read where the bots run: daemon down",
  );
  fireEvent.click(screen.getByRole("button", { name: /^Bo/ }));
  expect(await head("Bo")).toBeDefined();
});

test("reads where the bots run again once the daemon answers again", async () => {
  let down = true;
  const readBot = async (name: string) => {
    if (down) throw new Error("daemon down");
    return await stubCore().readBot(name);
  };
  const core = hubOf({ ...two, readBot });
  const shown = (answered: number, finding = false) => (
    <DaemonAnsweredContext.Provider value={answered}>
      <Chat
        finding={finding}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={core}
      />
    </DaemonAnsweredContext.Provider>
  );
  const { rerender } = render(shown(1));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read where the bots run: daemon down",
  );

  down = false;
  rerender(shown(2));

  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  rerender(shown(2, true));
  expect((await screen.findAllByText("This PC")).length).toBeGreaterThan(0);
});

test("says the engines could not be read", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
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

test("draws no status where the place could not say which bots work", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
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
  expect(within(await head("Ada")).queryByRole("img")).toBeNull();
});

test("lists only the bots the owner runs, and no person", async () => {
  const outside = who("org:acme", Kind.KindPerson, "Acme");
  render(
    <Chat
      finding
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        participants: async () => [ada, owner, outside],
        conversations: async () => [
          {
            with: "org:acme",
            unread: 0,
            name: "",
            title: "",
            archived: false,
            last: {
              id: "x1",
              kind: MessageKind.KindChat,
              sender: "org:acme",
              recipient: "owner",
              group: "",
              body: "Hello",
              repliedTo: "",
              Card: "",
              sentAt: "2026-12-11T10:00:00Z",
              state: State.StateSent,
            },
          },
        ],
      })}
    />,
  );
  const found = await screen.findByRole("group", { name: "Bots" });
  await waitFor(() =>
    expect(within(found).getAllByRole("radio")).toHaveLength(1),
  );
  expect(found.textContent).toContain("Ada");
  expect(screen.queryByText("Acme")).toBeNull();
});

test("keeps a draft per conversation and follows the bot chosen", async () => {
  const chat = (
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        ...two,
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [
            { ...placeBot("ada", false), available: undefined },
            placeBot("bo", true),
          ],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />
  );
  const signedIn = (shown: boolean) => (
    <HeldFor account="sam">{shown && chat}</HeldFor>
  );
  const view = render(signedIn(true));
  fireEvent.change(await screen.findByLabelText("Message to Ada"), {
    target: { value: "For Ada" },
  });
  // The place reports nothing of Ada, so nothing is said of how it stands.
  expect(within(await head("Ada")).queryByRole("img")).toBeNull();

  fireEvent.click(
    within(screen.getByRole("list", { name: "Chats" })).getByRole("button", {
      name: /^(?!Manage).*Bo/,
    }),
  );

  expect(await standing("Bo", "Working")).toBeDefined();
  expect(
    screen.getByLabelText<HTMLTextAreaElement>("Message to Bo").value,
  ).toBe("");

  fireEvent.click(screen.getByRole("button", { name: /^Ada/ }));

  expect(
    (await screen.findByLabelText<HTMLTextAreaElement>("Message to Ada")).value,
  ).toBe("For Ada");

  // Left for another screen and come back to.
  view.rerender(signedIn(false));
  view.rerender(signedIn(true));
  // The head of an open chat names Ada too, so the row is found in the list.
  fireEvent.click(
    within(await screen.findByRole("list", { name: "Chats" })).getByRole(
      "button",
      { name: /^Ada/ },
    ),
  );
  expect(
    (await screen.findByLabelText<HTMLTextAreaElement>("Message to Ada")).value,
  ).toBe("For Ada");
});

test("says no bot matches what finding was asked for", async () => {
  render(
    <Chat
      finding={true}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
    />,
  );
  await screen.findByRole("heading", {
    level: 1,
    name: "Ada",
    hidden: true,
  });

  fireEvent.change(screen.getByLabelText("To"), {
    target: { value: "zzz" },
  });

  expect(screen.getByText("No bot matches")).toBeDefined();
});

test("puts the new chat dialog away on Escape", async () => {
  const setFinding = vi.fn();
  render(
    <Chat
      finding={true}
      setFinding={setFinding}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
    />,
  );
  await screen.findByRole("heading", {
    level: 1,
    name: "Ada",
    hidden: true,
  });
  const find = screen.getByLabelText<HTMLInputElement>("To");
  fireEvent.change(find, { target: { value: "zzz" } });

  fireEvent.keyDown(find, { key: "Escape" });
  expect(setFinding).toHaveBeenCalledWith(false);
});

test("leaves finding open on an Escape that cancels an input method's composition", async () => {
  const setFinding = vi.fn();
  render(
    <Chat
      finding={true}
      setFinding={setFinding}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
    />,
  );
  await screen.findByRole("heading", {
    level: 1,
    name: "Ada",
    hidden: true,
  });
  const find = screen.getByLabelText<HTMLInputElement>("To");
  fireEvent.change(find, { target: { value: "에" } });

  fireEvent.keyDown(find, { key: "Escape", isComposing: true });
  fireEvent.keyDown(find, { key: "Escape", keyCode: 229 });
  expect(setFinding).not.toHaveBeenCalled();
  expect(find.value).toBe("에");
});

test("starts a chat with the bot finding names, and offers no person", async () => {
  const setFinding = vi.fn();
  render(
    <Chat
      finding={true}
      setFinding={setFinding}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        participants: async () => [
          owner,
          ada,
          bo,
          who("kim", Kind.KindPerson, "Kim"),
        ],
      })}
    />,
  );
  await screen.findByRole("heading", {
    level: 1,
    name: "Ada",
    hidden: true,
  });
  const bots = screen.getByRole("group", { name: "Bots" });
  const start = screen.getByRole<HTMLButtonElement>("button", {
    name: "Start chat",
  });

  expect(within(bots).queryByRole("radio", { name: /Kim/ })).toBeNull();
  expect(start.disabled).toBe(true);
  fireEvent.click(within(bots).getByRole("radio", { name: /Bo/ }));
  fireEvent.click(start);

  expect(setFinding).toHaveBeenCalledWith(false);
  expect(
    await screen.findByRole("heading", { level: 1, name: "Bo", hidden: true }),
  ).toBeDefined();
});

// A bot with one worker at work, whose panel leads to it.
const withWorker = (over: Partial<Core>) =>
  hubOf({
    workersOn: async () => true,
    workers: async () => [worker],
    worker: async () => ({ ...worker, questions: [] }),
    ...over,
  });
const worker = {
  id: "w1",
  bot: "ada",
  chat: "ada",
  name: "Compare quotes",
  work: "Compare three quotes.",
  state: "working",
  since: "2026-12-11T10:00:00Z",
  created: "2026-12-11T10:00:00Z",
  given: [],
  workedMs: 0,
} as unknown as HubWorker;

// Opens Ada's chat and takes the worker to the box of the next message.
async function tellOfWorker(core: Core) {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={core}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  fireEvent.click(screen.getByRole("button", { name: "This chat" }));
  fireEvent.click(await screen.findByText("Compare quotes"));
  fireEvent.click(
    await screen.findByRole("button", { name: "Talk to Ada about this" }),
  );
}

const write = (words: string) => {
  fireEvent.change(screen.getByLabelText("Message to Ada"), {
    target: { value: words },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
};

test("words about a worker go with its id, and the next ones with none", async () => {
  const send = vi.fn(async () => {});
  const sendAboutWorker = vi.fn(async () => {});
  await tellOfWorker(withWorker({ send, sendAboutWorker }));
  expect(document.activeElement).toBe(screen.getByLabelText("Message to Ada"));

  write("Only the cheapest");

  await waitFor(() =>
    expect(sendAboutWorker).toHaveBeenCalledWith(
      "w1",
      "Only the cheapest",
      undefined,
    ),
  );
  expect(send).not.toHaveBeenCalled();
  const remove = "Do not speak of the worker";
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: remove })).toBeNull(),
  );
  write("And thanks");
  await waitFor(() => expect(send).toHaveBeenCalledWith("ada", "And thanks"));
  expect(sendAboutWorker).toHaveBeenCalledTimes(1);
});

test("words about a worker take no file, and say so", async () => {
  const sendWithFiles = vi.fn(async () => {});
  const sendAboutWorker = vi.fn(async () => {});
  await tellOfWorker(withWorker({ sendWithFiles, sendAboutWorker }));
  fireEvent.change(
    document.querySelector<HTMLInputElement>("input[type=file]")!,
    { target: { files: [new File(["hi"], "notes.txt")] } },
  );
  await screen.findByText(/Files can’t go with a message about a worker/);

  write("See this");

  expect(sendAboutWorker).not.toHaveBeenCalled();
  expect(sendWithFiles).not.toHaveBeenCalled();
  fireEvent.click(
    screen.getByRole("button", { name: "Do not speak of the worker" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() => expect(sendWithFiles).toHaveBeenCalledTimes(1));
});

test("sends a file with the message", async () => {
  const sendWithFiles = vi.fn(async () => {});
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ sendWithFiles })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  const file = new File(["hi"], "notes.txt", { type: "text/plain" });

  fireEvent.change(
    document.querySelector<HTMLInputElement>("input[type=file]")!,
    {
      target: { files: [file] },
    },
  );
  expect(await screen.findByText("notes.txt")).toBeDefined();
  fireEvent.change(screen.getByLabelText("Message to Ada"), {
    target: { value: "See this" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() => expect(sendWithFiles).toHaveBeenCalledTimes(1));
  const [bot, body, files] = sendWithFiles.mock.calls[0] as unknown as [
    string,
    string,
    { name: string; type: string; data: string }[],
  ];
  expect([bot, body]).toEqual(["ada", "See this"]);
  expect(files).toEqual([
    { name: "notes.txt", type: "text/plain", data: btoa("hi") },
  ]);
});

test("has no topics to open, rename or close", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });

  expect(screen.queryByRole("button", { name: /topic/i })).toBeNull();
});

// A bot the organization placed on a cluster, as the platform lists it.
const placed = {
  grn: "grn:acme/iam/bot/cb",
  org: "acme",
  name: "Cleo",
  namespace: "team",
  instance: "grn:acme/iam/instance/9f",
  instanceName: "lab-1",
  ai: { engine: "codex", company: "OpenAI", model: "gpt-9" },
};

test("offers the bots on an organization's clusters by name and place, and chats with one without files", async () => {
  const send = vi.fn(async () => {});
  const chatBots = vi.fn(async () => [placed]);
  render(
    <Chat
      finding={true}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={[{ id: "acme", name: "Acme" }]}
      core={hubOf({
        participants: async () => [ada, owner],
        conversations: said(),
        chatBots,
        send,
      })}
    />,
  );

  const everyone = await screen.findByRole("group", { name: "Bots" });
  const row = await within(everyone).findByRole("radio", { name: /Cleo/ });
  expect(chatBots).toHaveBeenCalledWith("acme");
  // Where it runs is read after the list.
  await waitFor(() =>
    expect(row.closest("label")?.textContent).toBe("Cleolab-1"),
  );
  expect(within(everyone).getByRole("radio", { name: /Ada/ })).toBeDefined();

  fireEvent.click(row);
  fireEvent.click(screen.getByRole("button", { name: "Start chat" }));
  await screen.findByRole("heading", { level: 1, name: "Cleo", hidden: true });
  expect(screen.getByText("gpt-9")).toBeDefined();
  expect(
    screen.queryByRole("button", { name: "Attach files", hidden: true }),
  ).toBeNull();
  fireEvent.change(screen.getByLabelText("Message to Cleo"), {
    target: { value: "Hi" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send", hidden: true }));
  await waitFor(() =>
    expect(send).toHaveBeenCalledWith("grn:acme/iam/bot/cb", "Hi"),
  );
});

test("opens the chat a bot's profile in Bots asked for, a cluster's bot too, whose profile is its own", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={profileOf}
      newBot={() => {}}
      signInToClaude={() => {}}
      opened={{ participant: "grn:acme/iam/bot/cb", message: "" }}
      organizations={[{ id: "acme", name: "Acme" }]}
      core={hubOf({
        participants: async () => [ada, owner],
        conversations: said(),
        chatBots: async () => [placed],
      })}
    />,
  );

  fireEvent.click(
    within(
      await screen.findByRole("heading", { level: 1, name: "Cleo" }),
    ).getByRole("button"),
  );

  expect(
    screen.getByRole("complementary", { name: "Profile grn:acme/iam/bot/cb" })
      .textContent,
  ).toContain("lab-1");
});

test("names the organization whose cluster bots it could not read, and keeps the others' and the ones here", async () => {
  const bo = who("bo", Kind.KindBot, "Bo");
  render(
    <Chat
      finding={true}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={[
        { id: "acme", name: "Acme" },
        { id: "globex", name: "Globex" },
      ]}
      core={hubOf({
        participants: async () => [bo, owner],
        conversations: said("bo"),
        chatBots: async (org) => {
          if (org === "globex") throw new Error("offline");
          return [placed];
        },
      })}
    />,
  );

  expect(
    await screen.findByText(
      "Couldn’t read the bots on Globex’s clusters: offline",
    ),
  ).toBeTruthy();
  const everyone = await screen.findByRole("group", { name: "Bots" });
  expect(within(everyone).getByRole("radio", { name: /Cleo/ })).toBeDefined();
  expect(within(everyone).getByRole("radio", { name: /Bo/ })).toBeDefined();
});

test("a PC's own chat asks for no cluster's bots", async () => {
  const chatBots = vi.fn(async () => [placed]);
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ chatBots })}
    />,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });

  expect(chatBots).not.toHaveBeenCalled();
  expect(screen.queryByText("Cleo")).toBeNull();
});

test("a PC with no bot says so, as Bots does, and offers making one", async () => {
  const newBot = vi.fn();
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={newBot}
      signInToClaude={() => {}}
      core={hubOf({
        participants: async () => [owner],
        conversations: said(),
      })}
    />,
  );

  expect(
    await screen.findByRole("heading", { name: "No bot to chat with yet" }),
  ).toBeTruthy();
  expect(screen.queryByText("Make one, and its chat opens here.")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "New bot" }));
  expect(newBot).toHaveBeenCalledOnce();
});

// What the core answers of the PC's Claude login, at a daemon that names
// the bots that wait for a sign-in unless named says otherwise.
const claudeLogin =
  (state: string, waitingNamed = true): Core["login"] =>
  async () => ({
    state: LoginState.LoginRead,
    login: { harness: "claude-code", state },
    waitingNamed,
    detail: "",
  });

// A bot's chat at a place that holds no login of Claude's, with the
// accounts its daemon answers.
const signedOut = (
  listAccounts: Core["listAccounts"],
  {
    signInToClaude = () => {},
    ...over
  }: Partial<Core> & {
    signInToClaude?: () => void;
  } = {},
) => {
  const core = hubOf({
    login: claudeLogin("missing"),
    listAccounts,
    ...over,
  });
  return render(
    <AccountsProvider core={core}>
      <Chat
        finding={false}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={signInToClaude}
        core={core}
      />
    </AccountsProvider>,
  );
};
const signInLine = "Claude needs a sign-in";
// The default account as a daemon answers it, needing a sign-in.
const unsigned =
  (over: object): Core["listAccounts"] =>
  async (harness) => ({
    state: AccountsState.AccountsRead,
    detail: "",
    accounts:
      harness === "claude-code"
        ? [
            {
              id: "default",
              label: "",
              kind: "subscription",
              state: "missing",
              ...over,
            },
          ]
        : [],
  });

test.each([
  ["nothing was said yet", []],
  ["a message waits", [entry({ task: TaskState.TaskPending })]],
])(
  "asks for the sign-in a bot waits for once, where %s",
  async (_, entries) => {
    const signInToClaude = vi.fn();
    const startAccountLogin = vi.fn(stubCore().startAccountLogin);
    signedOut(unsigned({ signIn: "needed", waitingBots: ["ada"] }), {
      signInToClaude,
      startAccountLogin,
      conversation: async () => entries,
    });

    const line = await screen.findByRole("region", { name: signInLine });
    await act(async () => {});
    const buttons = screen.getAllByRole("button", { name: /sign in/i });
    expect(buttons).toHaveLength(1);
    expect(line.contains(buttons[0])).toBe(true);
    await act(async () => void fireEvent.click(buttons[0]));
    expect(startAccountLogin).toHaveBeenCalledWith("claude-code", "default");
    expect(signInToClaude).not.toHaveBeenCalled();
  },
);

test.each<[string, Core["listAccounts"]]>([
  [
    "keeps no accounts",
    async () => ({
      state: AccountsState.AccountsDaemonOlder,
      accounts: [],
      detail: "",
    }),
  ],
  ["names no bot that waits", unsigned({})],
])(
  "asks for the sign-in with the same line where the daemon %s, and opens it",
  async (_, listAccounts) => {
    const signInToClaude = vi.fn();
    signedOut(listAccounts, {
      login: claudeLogin("missing", false),
      signInToClaude,
      conversation: async () => [entry({ task: TaskState.TaskPending })],
    });

    const line = await screen.findByRole("region", { name: signInLine });
    expect(screen.getAllByRole("button", { name: /sign in/i })).toHaveLength(1);
    await screen.findByText(entry({}).body);
    expect(screen.queryByText("Waiting for Ada…")).toBeNull();
    fireEvent.click(within(line).getByRole("button", { name: "Sign in" }));
    expect(signInToClaude).toHaveBeenCalledOnce();
  },
);

test("asks for no sign-in in the chat of a bot the daemon does not name as waiting for one", async () => {
  const login = vi.fn(claudeLogin("missing"));
  signedOut(unsigned({}), { login });

  await screen.findByRole("heading", { level: 1, name: "Ada" });
  await waitFor(() => expect(login).toHaveBeenCalled());
  await act(async () => {});
  expect(screen.queryByRole("region", { name: signInLine })).toBeNull();
});

test("takes the line away once the sign-in it began is over, and does not bring it back", async () => {
  let done = false;
  const session = {
    id: "s1",
    state: "waitingForCode",
    takesCode: true,
    createdAt: "",
    updatedAt: "",
  };
  // The daemon says the login is missing a moment longer than its
  // accounts do.
  const login = vi.fn(claudeLogin("missing"));
  signedOut(
    async (harness) =>
      unsigned(
        done ? { state: "ready" } : { signIn: "needed", waitingBots: ["ada"] },
      )(harness),
    {
      login,
      startAccountLogin: async () => ({
        state: LoginState.LoginRead,
        login: { harness: "claude-code", state: "missing", session },
        detail: "",
      }),
      answerAccountLogin: async () => {
        done = true;
        return {
          state: LoginState.LoginRead,
          login: {
            harness: "claude-code",
            state: "loggedIn",
            session: { ...session, state: "succeeded" },
          },
          detail: "",
        };
      },
    },
  );

  const line = await screen.findByRole("region", { name: signInLine });
  fireEvent.click(within(line).getByRole("button", { name: "Sign in" }));
  fireEvent.paste(await screen.findByLabelText("Paste the code"), {
    clipboardData: { getData: () => "code#1" },
  });
  await waitFor(() =>
    expect(screen.queryByRole("region", { name: signInLine })).toBeNull(),
  );
  await act(async () => {});
  expect(screen.queryByRole("region", { name: signInLine })).toBeNull();
});

test("takes the line of a daemon that names no waiting bot away with the accounts' next answer after a sign-in", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let state = "missing";
  signedOut(async (harness) => unsigned({ state })(harness), {
    login: async () => claudeLogin(state, false)(),
  });
  await screen.findByRole("region", { name: signInLine });

  state = "loggedIn";
  await act(async () => void (await vi.advanceTimersByTimeAsync(10_000)));
  expect(screen.queryByRole("region", { name: signInLine })).toBeNull();
});

test.each([
  ["on the PC's login", [], true],
  ["on a model key", [{ bot: "ada" }], false],
])(
  "asks to update a Claude Code too old for a sign-in to a bot %s",
  async (_, uses, asks) => {
    signedOut(
      unsigned({ signIn: "needed", waitingBots: uses.length ? [] : ["ada"] }),
      {
        login: claudeLogin("unsupported"),
        secrets: async () => [
          {
            id: "s",
            name: "key",
            kind: SecretKind.KindModel,
            provider: SecretProvider.ProviderAnthropic,
            allowedModels: ["m"],
            uses,
          } as Secret,
        ],
        conversation: async () => [entry({ task: TaskState.TaskPending })],
      },
    );

    await screen.findByText(entry({}).body);
    await act(async () => {});
    expect(
      screen.queryAllByRole("region", { name: "Claude Code needs an update" }),
    ).toHaveLength(asks ? 1 : 0);
    expect(screen.queryByRole("region", { name: signInLine })).toBeNull();
    expect(screen.queryByRole("button", { name: /sign in/i })).toBeNull();
  },
);

test.each([
  ["a bot of the account in use", ["ada"], 1],
  ["a bot that runs elsewhere", ["zoe"], 0],
])("asks to update an old Claude Code to %s alone", async (_, bots, asks) => {
  signedOut(unsigned({ state: "ready", inUse: true, bots }), {
    login: claudeLogin("unsupported"),
    conversation: async () => [entry({ task: TaskState.TaskPending })],
  });

  await screen.findByText(entry({}).body);
  await act(async () => {});
  expect(
    screen.queryAllByRole("region", { name: "Claude Code needs an update" }),
  ).toHaveLength(asks);
  expect(screen.queryByRole("region", { name: signInLine })).toBeNull();
});

test.each([
  ["names no waiting bot", false, 0],
  ["names the bots that wait", true, 2],
])(
  "reads the login of a daemon that %s again with its accounts while no line is up",
  async (_, waitingNamed, more) => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const login = vi.fn(claudeLogin("loggedIn", waitingNamed));
    signedOut(unsigned({ state: "ready" }), { login });
    await screen.findByRole("heading", { level: 1, name: "Ada" });
    await act(async () => void (await vi.advanceTimersByTimeAsync(1_000)));

    login.mockClear();
    await act(async () => void (await vi.advanceTimersByTimeAsync(10_000)));
    await act(async () => void (await vi.advanceTimersByTimeAsync(10_000)));
    expect(login).toHaveBeenCalledTimes(more);
  },
);

test("asks for no sign-in where a bot has a model key of its own and the daemon names no waiting bot", async () => {
  const secrets = vi.fn(async () => [
    {
      id: "s",
      name: "key",
      kind: SecretKind.KindModel,
      provider: SecretProvider.ProviderAnthropic,
      allowedModels: ["m"],
      uses: [{ bot: "ada" }],
    } as Secret,
  ]);
  signedOut(unsigned({}), { login: claudeLogin("missing", false), secrets });

  await screen.findByRole("heading", { level: 1, name: "Ada" });
  await waitFor(() => expect(secrets).toHaveBeenCalled());
  await act(async () => {});
  expect(screen.queryByRole("region", { name: signInLine })).toBeNull();
});

test("says in a bot's chat that its workspace is blocked where the host sandbox is not ready, and nothing where it is", async () => {
  const status =
    (ready: boolean): Core["daemonStatus"] =>
    async () => ({
      state: ListingState.ListingRead,
      status: {
        version: "0.1.0",
        kind: "pc",
        providers: [{ name: "host-sandbox", ready, message: "not linked" }],
        developerModeKnown: true,
        developerMode: false,
      },
      detail: "",
      user: "",
      daemonOlder: false,
    });
  const chat = (daemonStatus: Core["daemonStatus"]) =>
    render(
      <Chat
        finding={false}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={hubOf({ daemonStatus })}
      />,
    );
  const said =
    "Ada has no workspace: this PC’s sandbox is blocked. Open Advanced to see why.";

  chat(status(true));
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  await act(async () => {});
  expect(screen.queryByText(said)).toBeNull();
  cleanup();

  chat(status(false));
  await screen.findByText(said);
});

test("says in a bot's chat that Claude Code is not installed, how to install it, and offers no sign-in", async () => {
  let state = "notInstalled";
  // Its login had ended before it was removed.
  signedOut(unsigned({ signIn: "needed", waitingBots: ["ada"] }), {
    login: async () => claudeLogin(state)(),
  });

  await screen.findByText(
    "Ada can’t answer: Claude Code isn’t installed on this PC.",
  );
  expect(
    screen.getByText("curl -fsSL https://claude.ai/install.sh | bash"),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: /sign in/i })).toBeNull();
  // Once it is installed, checking again offers the sign-in.
  state = "missing";
  fireEvent.click(screen.getByRole("button", { name: "Check again" }));
  await screen.findByRole("region", { name: signInLine });
});

test("fetches Claude Code from a bot's chat on a Mac that lacks it", async () => {
  let installed = false;
  signedOut(unsigned({ signIn: "needed", waitingBots: ["ada"] }), {
    login: async () => claudeLogin(installed ? "missing" : "notInstalled")(),
    engines: async () =>
      catalog.slice(0, 1).map((each) => ({
        ...each,
        fetched: true,
        installed,
      })),
    engineFetches: async () => [
      {
        harness: "claude-code",
        installed,
        size: 200_000_000,
        fetching: false,
        done: 0,
        failure: "",
        maker: "Anthropic",
        license: "Their terms",
        terms: "https://example.com/terms",
      },
    ],
    fetchEngine: async () => {
      installed = true;
    },
  });

  fireEvent.click(await screen.findByRole("button", { name: "Download" }));

  await screen.findByRole("region", { name: signInLine }, { timeout: 3000 });
  expect(screen.queryByText(/install\.sh/)).toBeNull();
});

test("says why an automation's message was not run on a login", async () => {
  const why = /Stopped: the bot runs on a login now/;
  const conversation = async () => [
    entry({ task: TaskState.TaskFailed, reason: "automationOnLogin" }),
  ];
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ conversation })}
    />,
  );

  expect(await screen.findByText(why)).toBeTruthy();
});

test("says why a message got no answer in one place, then offers only to send it again", async () => {
  let state = "notInstalled";
  signedOut(unsigned({ signIn: "needed", waitingBots: [] }), {
    login: async () => claudeLogin(state)(),
    conversation: async () => [entry({ task: TaskState.TaskFailed })],
  });

  await screen.findByText(
    "Ada can’t answer: Claude Code isn’t installed on this PC.",
  );
  await screen.findByText("Hello");
  expect(screen.queryByText("Ada couldn’t answer this.")).toBeNull();
  expect(screen.queryByRole("button", { name: "Send again" })).toBeNull();

  state = "signedIn";
  fireEvent.click(screen.getByRole("button", { name: "Check again" }));
  expect(
    await screen.findByRole("button", { name: "Send again" }),
  ).toBeTruthy();
  expect(screen.queryByText("Ada couldn’t answer this.")).toBeNull();
});

const openPlaced = (core: Partial<Core>) =>
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      opened={{ participant: placed.grn, message: "" }}
      organizations={[{ id: "acme", name: "Acme" }]}
      core={hubOf({
        participants: async () => [ada, owner],
        chatBots: async () => [placed],
        ...core,
      })}
    />,
  );

// The owner's words to the bot on a cluster, and its answer to them.
const asked = (id: string, body: string, over: Partial<Entry> = {}) =>
  entry({ id, body, recipient: placed.grn, ...over });
const replied = (id: string, repliedTo: string) =>
  entry({
    id,
    body: "done",
    sender: placed.grn,
    recipient: "owner",
    repliedTo,
  });

test("marks a message to a cluster bot a later one's answer passed by, and takes the mark off once it was sent again", async () => {
  let said = [asked("1", "first"), asked("2", "second"), replied("3", "2")];
  const sendAgain = vi.fn(async (_: string, id: string) => {
    said = [
      ...said,
      asked("4", "first", {
        repliedTo: id,
        Card: "",
        sentAt: new Date().toISOString(),
      }),
    ];
  });
  openPlaced({ sendAgain, conversation: async () => said });

  expect(await screen.findByText("No answer came.")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Send again" }));

  await waitFor(() => expect(screen.queryByText("No answer came.")).toBeNull());
  expect(sendAgain).toHaveBeenCalledWith(placed.grn, "1");
  expect(screen.getByRole("status").textContent).toBe("Waiting for Cleo…");
});

test("says of messages queued for a cluster bot that there is no answer yet, and offers to send only the newest", async () => {
  openPlaced({
    conversation: async () => [
      asked("1", "first"),
      asked("2", "second"),
      asked("3", "third"),
    ],
  });

  expect(await screen.findAllByText("No answer yet.")).toHaveLength(3);
  expect(screen.queryByText("No answer came.")).toBeNull();
  expect(screen.getAllByRole("button", { name: "Send again" })).toHaveLength(1);
});

test("sends a failed message of a bot here again", async () => {
  let said = [entry({ task: TaskState.TaskFailed })];
  const sendAgain = vi.fn(async () => {
    said = [
      ...said,
      entry({ id: "2", repliedTo: "1", task: TaskState.TaskPending }),
    ];
  });
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ sendAgain, conversation: async () => said })}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Send again" }));

  await waitFor(() =>
    expect(screen.queryByText("Ada couldn’t answer this.")).toBeNull(),
  );
  expect(sendAgain).toHaveBeenCalledWith("ada", "1");
});

test("sends a message again once, however long the chat takes to be read again", async () => {
  const sendAgain = vi.fn(async () => {});
  let reads = 0;
  openPlaced({
    sendAgain,
    conversation: async () => {
      reads += 1;
      if (reads > 1) throw new Error("offline");
      return [asked("1", "first")];
    },
  });

  const button = await screen.findByRole("button", { name: "Send again" });
  fireEvent.click(button);
  fireEvent.click(button);
  await waitFor(() => expect(reads).toBeGreaterThan(1));
  fireEvent.click(button);

  expect(sendAgain).toHaveBeenCalledTimes(1);
  expect(button).toHaveProperty("disabled", true);
});

test("keeps Send again pressed while another chat is opened and back", async () => {
  const sendAgain = vi.fn(() => new Promise<void>(() => {}));
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        sendAgain,
        participants: async () => [ada, who("bo", Kind.KindBot, "Bo"), owner],
        conversations: said("ada", "bo"),
        conversation: async (other: string) =>
          other === "ada" ? [entry({ task: TaskState.TaskFailed })] : [],
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Send again" }));

  fireEvent.click(screen.getByRole("button", { name: /^Bo/ }));
  await screen.findByRole("heading", { level: 1, name: "Bo" });
  fireEvent.click(screen.getByRole("button", { name: /^Ada/ }));

  const again = await screen.findByRole("button", { name: "Send again" });
  expect(again).toHaveProperty("disabled", true);
});

// The chat with Ada where one message is given to it and was started,
// and the place lists the bot as given.
const givenChat = (bot: Bot) =>
  hubOf({
    conversation: async () => [
      entry({ id: "q", recipient: "ada", task: TaskState.TaskGiven }),
    ],
    conversationEvents: async () => [
      {
        id: "s",
        kind: EventKind.EventWorkerStart,
        sender: "ada",
        task: "q",
        tool: "",
        body: "",
        at: "2026-12-11T10:00:00Z",
      },
    ],
    listBots: async () => ({
      state: ListingState.ListingRead,
      bots: [bot],
      detail: "",
      user: "",
      daemonOlder: false,
    }),
  });

test.each<[string, Bot, string]>([
  ["holds its task", placeBot("ada", true), "Working"],
  ["is stopped", { ...placeBot("ada", true), stopped: true }, "Waiting for"],
  [
    "cannot be reached",
    { ...placeBot("ada", true), fault: Fault.Unresponsive },
    "Waiting for",
  ],
])(
  "says a started task of a bot that %s by what the bot does now",
  async (_, bot, said) => {
    render(
      <Chat
        finding={false}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={givenChat(bot)}
      />,
    );

    const line = await screen.findByText(new RegExp(`^${said}`), {
      selector: "[role=status]",
    });
    // The face in the head has a status once the place has answered.
    await within(await head("Ada")).findByRole("img");
    expect(line.textContent).toMatch(new RegExp(`^${said}`));
  },
);

test("marks a chat read only once its window is in use", async () => {
  const focus = vi.spyOn(document, "hasFocus").mockReturnValue(false);
  const markChatRead = vi.fn(async () => {});
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ conversation: async () => [entry({})], markChatRead })}
    />,
  );
  await screen.findByText("Hello");
  expect(markChatRead).not.toHaveBeenCalled();

  focus.mockReturnValue(true);
  act(() => void dispatchEvent(new Event("focus")));

  await waitFor(() => expect(markChatRead).toHaveBeenCalledWith("ada"));
  focus.mockRestore();
});

test("starts no chat with a picked bot the search hides", async () => {
  const setFinding = vi.fn();
  render(
    <Chat
      finding={true}
      setFinding={setFinding}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({})}
    />,
  );
  fireEvent.click(await screen.findByRole("radio", { name: /Ada/ }));
  const start = screen.getByRole<HTMLButtonElement>("button", {
    name: "Start chat",
  });
  expect(start.disabled).toBe(false);

  const search = screen.getByLabelText("To");
  fireEvent.change(search, { target: { value: "zzz" } });
  fireEvent.submit(search.closest("form")!);

  expect(start.disabled).toBe(true);
  expect(setFinding).not.toHaveBeenCalled();
});

test("counts another bot's answer as no tool used", async () => {
  const step = (id: string, kind: EventKind, tool: string) => ({
    id,
    kind,
    sender: "bo",
    task: "q",
    tool,
    body: "Done",
    at: "2026-12-11T10:00:10Z",
  });
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        conversation: async () => [
          entry({ id: "q", recipient: "ada", task: TaskState.TaskFailed }),
        ],
        conversationEvents: async () => [
          step("a", EventKind.EventToolUse, "send_chat"),
          step("b", EventKind.EventAnswer, ""),
        ],
      })}
    />,
  );

  expect(await screen.findByText("Tools used: 1")).toBeDefined();
});

const bothOrgs = [
  { id: "acme", name: "Acme" },
  { id: "globex", name: "Globex" },
];

const chatOf = (core: ReturnType<typeof hubOf>) =>
  render(
    <Chat
      finding={true}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={bothOrgs}
      core={core}
    />,
  );

test("draws this PC's bots and each organization's as it answers, and names one that does not in time", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let calls = 0;
  chatOf(
    hubOf({
      participants: async () => [ada, owner],
      conversations: said("ada"),
      chatBots: (org) => {
        if (org === "acme") return Promise.resolve([placed]);
        calls += 1;
        return new Promise(() => {});
      },
    }),
  );

  const everyone = await screen.findByRole("group", { name: "Bots" });
  await within(everyone).findByRole("radio", { name: /Cleo/ });
  expect(within(everyone).getByRole("radio", { name: /Ada/ })).toBeDefined();
  expect(screen.queryByRole("alert")).toBeNull();

  await act(() => vi.advanceTimersByTimeAsync(TASK_WAIT));

  const line = screen.getByText(
    "Couldn’t read the bots on Globex’s clusters: no answer in time",
  );
  fireEvent.click(
    within(line.parentElement!).getByRole("button", {
      name: "Try again",
      // The dialog a chat is started from is over the screen.
      hidden: true,
    }),
  );
  expect(calls).toBe(2);
  expect(screen.queryByText(/no answer in time/)).toBeNull();
});

test("says nothing of having no bot while an organization is asked or has not answered", async () => {
  let fail = (_: Error) => {};
  chatOf(
    hubOf({
      participants: async () => [owner],
      chatBots: (org) =>
        org === "acme"
          ? Promise.resolve([])
          : new Promise((_, reject) => (fail = reject)),
    }),
  );
  const none = "No bot to chat with yet";
  await act(async () => {});
  expect(screen.queryByText(none)).toBeNull();

  await act(async () => fail(new Error("offline")));

  await screen.findByText(
    "Couldn’t read the bots on Globex’s clusters: offline",
  );
  expect(screen.queryByText(none)).toBeNull();
});

// jsdom lays nothing out, so a task's card is told it is not on screen.
const stubScreen = () => {
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
      unobserve() {}
    },
  );
};

// Makes a task from the open chat's message and answers the space it
// was made in.
const taskSpaceOf = async (create: ReturnType<typeof vi.fn>) => {
  await userEvent.click(
    await screen.findByRole("button", { name: "Message actions" }),
  );
  await userEvent.click(
    await screen.findByRole("menuitem", { name: "Create task" }),
  );
  // The task's window, whose button is not the composer's.
  const window = await screen.findByRole("dialog");
  fireEvent.click(within(window).getByRole("button", { name: "Create" }));
  await waitFor(() => expect(create).toHaveBeenCalled());
  return create.mock.calls[0][0] as string;
};

const taskChat = (
  bot: string,
  create: ReturnType<typeof vi.fn>,
  chatBots: (org: string) => Promise<(typeof placed)[]>,
  organizations: { id: string; name: string }[],
) => {
  work.create = create;
  const calls = {
    ...taskCalls,
    cards: async () => ({}),
    keepCard: async () => {},
  } as unknown as TaskCalls;
  const core = hubOf({
    participants: async () => [ada, owner],
    conversations: said(bot),
    conversation: async () => [
      entry({ sender: bot, recipient: "owner", body: "Ship it" }),
    ],
    chatBots,
  });
  const screenOf = (of: typeof organizations) => (
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      openLink={() => {}}
      organizations={of}
      openTask={() => {}}
      cowork={{
        coworkSpace: () => ({
          ...fakeCowork([]),
          people: async () => [
            { id: "u1", name: "Sam", bot: false, you: true },
          ],
        }),
        tasks: calls,
      }}
      core={core}
    />
  );
  const { rerender } = render(screenOf(organizations));
  return (of: typeof organizations) => rerender(screenOf(of));
};

// A task made in a chat, which the fake answers as made.
const creating = () =>
  vi.fn(async () => {
    throw new Error("kept open");
  });

test.each([
  ["this PC's bot goes to the person's own space", "ada", ""],
  ["a cluster's bot goes to its organization's", placed.grn, "acme"],
])("a task made in a chat with %s", async (_, bot, space) => {
  stubScreen();
  const create = creating();
  taskChat(bot, create, async () => [placed], [{ id: "acme", name: "Acme" }]);

  expect(await taskSpaceOf(create)).toBe(space);
});

test("keeps a cluster bot's chat in its organization's space while the bots can't be read", async () => {
  stubScreen();
  const create = creating();
  let reads = 0;
  const rerender = taskChat(
    placed.grn,
    create,
    async (org) => {
      if (org !== "acme") return [];
      reads += 1;
      if (reads > 1) throw new Error("offline");
      return [placed];
    },
    [{ id: "acme", name: "Acme" }],
  );
  await screen.findByRole("heading", { level: 1, name: "Cleo" });

  // Joining another organization asks them all again.
  rerender(bothOrgs);
  await screen.findByText("Couldn’t read the bots on Acme’s clusters: offline");

  expect(await taskSpaceOf(create)).toBe("acme");
});

test("drops an answer that arrives after a later ask of the same organization", async () => {
  let late = (_: Error) => {};
  let reads = 0;
  const chatBots = (org: string) => {
    if (org !== "acme") return Promise.resolve([]);
    reads += 1;
    return reads === 1
      ? new Promise<(typeof placed)[]>((_, reject) => (late = reject))
      : Promise.resolve([placed]);
  };
  const rerender = taskChat("ada", creating(), chatBots, [
    { id: "acme", name: "Acme" },
  ]);
  await waitFor(() => expect(reads).toBe(1));
  rerender(bothOrgs);
  await waitFor(() => expect(reads).toBe(2));

  await act(async () => late(new Error("offline")));

  expect(screen.queryByText(/offline/)).toBeNull();
});

test("holds the place of the conversation while the latest chat's organization is asked", async () => {
  chatOf(
    hubOf({
      participants: async () => [ada, owner],
      conversations: said(placed.grn),
      chatBots: () => new Promise(() => {}),
    }),
  );
  await screen.findByRole("group", { name: "Bots" });
  await act(async () => {});

  expect(
    screen.getByRole("status", { hidden: true }).getAttribute("aria-busy"),
  ).toBe("true");
});

// An organization's chat with the bot placed on its cluster.
const clusterChat = {
  org: "acme",
  with: placed.grn,
  group: false,
  lastId: "m9",
  lastAt: "2099-01-01T00:00:00Z",
  unread: 3,
  teams: ["Platform"],
  moreTeams: 1,
};

const acmeChats = (over: Partial<Core>) =>
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={[{ id: "acme", name: "Acme" }]}
      core={hubOf({
        conversations: said("ada"),
        chatBots: async () => [placed],
        ...over,
      })}
    />,
  );

const rowsOf = async (count: number) => {
  const list = await screen.findByRole("list", { name: "Chats" });
  await waitFor(() => expect(list.children).toHaveLength(count));
  return list;
};

test("lists an organization's chats with this PC's, the latest first, with their team, status and unread", async () => {
  const readOrgChat = vi.fn(async () => {});
  acmeChats({
    orgChats: async () => ({
      chats: [
        clusterChat,
        // A person's chat and a group's are not opened on the desktop.
        { ...clusterChat, with: "grn:acme/iam/user/sam" },
        { ...clusterChat, with: "grn:acme/iam/group/g", group: true },
      ],
      orgs: [{ org: "acme", name: "Acme", state: "read" }],
    }),
    presence: async () => [
      { who: placed.grn, status: "working", doing: "", judged: "", reason: "" },
    ],
    conversation: async () => [entry({ id: "m9" })],
    readOrgChat,
  });

  const list = await rowsOf(2);

  const first = within(list.children[0] as HTMLElement);
  expect(list.children[0].textContent).toMatch(/Cleo.*Acme Platform \+1$/);
  expect(await first.findByRole("img", { name: "Working" })).toBeDefined();
  expect(list.children[1].textContent).toMatch(/^Ada/);
  // The latest chat opens, and is read up to its last message.
  await waitFor(() =>
    expect(readOrgChat).toHaveBeenCalledWith(placed.grn, "m9"),
  );
});

test("says an organization whose chats were not read, and reads it alone again", async () => {
  const chatsOfOrg = vi.fn(async () => ({
    chats: [{ ...clusterChat, unread: 0 }],
    orgs: [{ org: "acme", name: "Acme", state: "read" }],
  }));
  acmeChats({
    orgChats: async () => ({
      chats: [],
      orgs: [{ org: "acme", name: "Acme", state: "unavailable" }],
    }),
    chatsOfOrg,
  });
  await rowsOf(1);

  fireEvent.click(await screen.findByRole("button", { name: "Try again" }));

  await rowsOf(2);
  expect(chatsOfOrg).toHaveBeenCalledWith("acme");
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull(),
  );
});

test("draws a bot an organization says nothing of as offline", async () => {
  acmeChats({
    orgChats: async () => ({ chats: [clusterChat] }),
    presence: async () => [],
    conversation: async () => [entry({ id: "m9" })],
  });
  const list = await rowsOf(2);

  expect(
    await within(list.children[0] as HTMLElement).findByRole("img", {
      name: "Offline",
    }),
  ).toBeDefined();
});

test("opens no chat before the organizations answered which is the latest", async () => {
  let answer = (_: { chats: (typeof clusterChat)[] }) => {};
  const markChatRead = vi.fn(async () => {});
  acmeChats({
    orgChats: () => new Promise((done) => (answer = done)),
    conversation: async () => [entry({ id: "m9" })],
    markChatRead,
  });
  await rowsOf(1);
  expect(screen.queryByRole("heading", { level: 1 })).toBeNull();

  await act(async () => answer({ chats: [clusterChat] }));

  expect(
    await screen.findByRole("heading", { level: 1, name: "Cleo" }),
  ).toBeDefined();
  expect(markChatRead).not.toHaveBeenCalled();
});

test("opens this PC's chat after a moment, without marking it read", async () => {
  const markChatRead = vi.fn(async () => {});
  acmeChats({
    orgChats: () => new Promise(() => {}),
    conversation: async () => [entry({})],
    markChatRead,
  });

  expect(
    await screen.findByRole(
      "heading",
      { level: 1, name: "Ada" },
      { timeout: 3000 },
    ),
  ).toBeDefined();
  await screen.findByText("Hello");
  expect(markChatRead).not.toHaveBeenCalled();

  const list = screen.getByRole("list", { name: "Chats" });
  fireEvent.click(within(list).getByRole("button", { name: /^Ada/ }));
  await waitFor(() => expect(markChatRead).toHaveBeenCalled());
});

test("offers to read the chats again where none could be read", async () => {
  const orgChats = vi
    .fn()
    .mockRejectedValueOnce(new Error("down"))
    .mockResolvedValue({ chats: [clusterChat] });
  acmeChats({ orgChats });

  const alert = await screen.findByRole("alert");
  fireEvent.click(
    within(alert.parentElement!).getByRole("button", { name: "Try again" }),
  );

  await rowsOf(2);
});

test("narrows the chats to one organization, and back", async () => {
  acmeAndGlobex();
  const list = await rowsOf(3);

  fireEvent.pointerDown(
    screen.getByRole("button", { name: "All organizations" }),
    { button: 0, ctrlKey: false },
  );
  fireEvent.click(await screen.findByRole("menuitemradio", { name: /Acme/ }));

  expect(list.children).toHaveLength(1);
  expect(list.children[0].textContent).toMatch(/^Cleo/);

  fireEvent.pointerDown(screen.getByRole("button", { name: "Acme" }), {
    button: 0,
    ctrlKey: false,
  });
  fireEvent.click(
    await screen.findByRole("menuitemradio", { name: /All organizations/ }),
  );

  expect(list.children).toHaveLength(3);
});

test("offers no organization where the chats are of one alone", async () => {
  acmeChats({ orgChats: async () => acmeRead });
  await rowsOf(2);

  expect(
    screen.queryByRole("button", { name: "All organizations" }),
  ).toBeNull();
});

test("offers no organization where the chats are all this PC's", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({ conversations: said("ada") })}
    />,
  );
  await rowsOf(1);

  expect(
    screen.queryByRole("button", { name: "All organizations" }),
  ).toBeNull();
});

test("counts the unread of this PC's chats and of the organizations' bots together", async () => {
  const core = hubOf({
    conversations: async () =>
      (await said("ada")("owner")).map((one) => ({ ...one, unread: 2 })),
    chatBots: async () => [placed],
    // A bot no longer offered has no chat to open, so none to count.
    orgChats: async () => ({
      chats: [clusterChat, { ...clusterChat, with: "grn:acme/iam/bot/gone" }],
    }),
  });
  const { result } = renderHook(() => useUnreadChats(core, undefined, "acme"));

  await waitFor(() => expect(result.current.count).toBe(5));
});

const acmeRead = {
  chats: [clusterChat],
  orgs: [{ org: "acme", name: "Acme", state: "read" }],
};

// The filter is offered between two organizations.
const globexBot = {
  ...placed,
  grn: "grn:globex/iam/bot/dx",
  org: "globex",
  name: "Dex",
};
const twoOrgs = {
  organizations: [
    { id: "acme", name: "Acme" },
    { id: "globex", name: "Globex" },
  ],
  chatBots: async (org: string) => (org === "acme" ? [placed] : [globexBot]),
  orgChats: async () => ({
    chats: [
      clusterChat,
      { ...clusterChat, org: "globex", with: globexBot.grn, unread: 0 },
    ],
    orgs: [
      { org: "acme", name: "Acme", state: "read" },
      { org: "globex", name: "Globex", state: "read" },
    ],
  }),
};

const acmeAndGlobex = (over: Partial<Core> = {}) =>
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={twoOrgs.organizations}
      core={hubOf({
        conversations: said("ada"),
        chatBots: twoOrgs.chatBots,
        orgChats: twoOrgs.orgChats,
        ...over,
      })}
    />,
  );

const onlyAcme = async () => {
  fireEvent.pointerDown(
    screen.getByRole("button", { name: /All organizations/ }),
    { button: 0, ctrlKey: false },
  );
  fireEvent.click(
    await screen.findByRole("menuitemradio", { name: /Acme/, checked: false }),
  );
};

test("says a deleted bot that left no name is deleted once in its row", async () => {
  acmeChats({
    chatBots: async () => [],
    orgChats: async () => ({
      chats: [{ ...clusterChat, with: "grn:acme/iam/bot/decl-1", gone: true }],
    }),
  });

  const list = await screen.findByRole("list", { name: "Chats" });
  await waitFor(() => expect(list.textContent).toContain("Deleted bot"));
  expect(within(list).getAllByText("Deleted bot")).toHaveLength(1);
  expect(list.textContent).not.toContain("decl-1");
});

test("says in the head of a deleted bot what its row says", async () => {
  acmeChats({
    chatBots: async () => [],
    orgChats: async () => ({
      ...acmeRead,
      chats: [{ ...clusterChat, gone: true, withName: "Cleo" }],
    }),
  });

  await waitFor(async () =>
    expect((await head("Cleo")).textContent).toContain("Deleted bot"),
  );
  expect((await head("Cleo")).textContent).not.toContain("My bot");
});

test("says why a cluster's bot is marked as not there", async () => {
  acmeChats({
    orgChats: async () => acmeRead,
    presence: async () => [
      {
        who: placed.grn,
        status: "offline",
        doing: "",
        judged: "False",
        reason: "Stopped",
      },
    ],
  });

  expect(await standing("Cleo", "Stopped")).toBeDefined();
  // The row of the shared list says the same as the head.
  const list = await screen.findByRole("list", { name: "Chats" });
  expect(within(list).getByRole("img", { name: "Stopped" })).toBeDefined();
});

test("says in the head of an organization's bot its team and how it stands", async () => {
  acmeChats({
    orgChats: async () => acmeRead,
    presence: async () => [
      { who: placed.grn, status: "working", doing: "", judged: "", reason: "" },
    ],
  });

  expect(await standing("Cleo", "Working")).toBeDefined();
  expect((await head("Cleo")).textContent).toContain("Acme Platform +1");
});

test("draws a bot that pauses after its task as still working", async () => {
  acmeChats({
    organizations: undefined,
    listBots: async () => ({
      state: ListingState.ListingRead,
      bots: [{ ...placeBot("ada", true), stopping: true }],
      detail: "",
      user: "",
      daemonOlder: false,
    }),
  });

  expect(await standing("Ada", "Working")).toBeDefined();
});

test("marks the organization choice where a chat it leaves out has unread", async () => {
  acmeAndGlobex({
    conversations: async () =>
      (await said("ada")("owner")).map((one) => ({ ...one, unread: 2 })),
  });
  await rowsOf(3);
  const choice = () => screen.getByRole("button", { name: /^Acme|^All org/ });
  expect(choice().querySelector("[data-slot=unread-dot]")).toBeNull();

  await onlyAcme();

  await rowsOf(1);
  expect(choice().querySelector("[data-slot=unread-dot]")).not.toBeNull();
});

test("lists every organization again when a chat outside the choice is asked for", async () => {
  const core = hubOf({
    conversations: said("ada"),
    chatBots: twoOrgs.chatBots,
    orgChats: twoOrgs.orgChats,
  });
  const chat = (opened?: { participant: string; message: string }) => (
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={twoOrgs.organizations}
      opened={opened}
      core={core}
    />
  );
  const { rerender } = render(chat());
  await rowsOf(3);
  await onlyAcme();
  await rowsOf(1);

  rerender(chat({ participant: "ada", message: "" }));

  await rowsOf(3);
  expect(
    screen.getByRole("button", { name: "All organizations" }),
  ).toBeDefined();
});

test("keeps whose an organization's bot is while the organization is asked again", async () => {
  let reads = 0;
  const core = hubOf({
    conversations: said(),
    chatBots: async (org: string) => {
      if (org !== "acme") return [];
      reads += 1;
      if (reads > 1) throw new Error("offline");
      return [placed];
    },
    orgChats: async () => acmeRead,
  });
  const chat = (orgs: { id: string; name: string }[]) => (
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      organizations={orgs}
      core={core}
    />
  );
  const acme = { id: "acme", name: "Acme" };
  const { rerender } = render(chat([acme]));
  await head("Cleo");

  // Joining another organization asks them all again.
  rerender(chat([acme, { id: "globex", name: "Globex" }]));
  await screen.findByText("Couldn’t read the bots on Acme’s clusters: offline");

  const top = await head("Cleo");
  expect(top.textContent).toContain("Acme");
  expect(top.textContent).not.toContain("My bot");
});

test.each([
  ["follows a sign-in's step from the end", 0, true],
  ["leaves one who reads above where they are", 500, false],
])("%s", async (_, below, follows) => {
  const scrolled = recordScrolls();
  const core = hubOf({
    conversation: async () => [entry({ body: "Plan the launch" })],
    listAccounts: async (harness: string) => ({
      state: AccountsState.AccountsRead,
      detail: "",
      accounts:
        harness === "claude-code"
          ? [
              {
                id: "default",
                label: "",
                kind: "subscription",
                state: "expired",
                signIn: "needed",
                waitingBots: ["ada"],
              },
            ]
          : [],
    }),
    startAccountLogin: async () => ({
      state: LoginState.LoginRead,
      detail: "",
      login: {
        harness: "claude-code",
        state: "missing",
        session: { id: "s1", state: "waitingForCode", takesCode: true },
      } as never,
    }),
  });
  render(
    <AccountsProvider core={core}>
      <Chat
        finding={false}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={core}
        opened={{ participant: "ada", message: "" }}
      />
    </AccountsProvider>,
  );
  const button = await screen.findByRole("button", { name: "Sign in" });
  const view = (await screen.findByText("Plan the launch")).closest(
    ".overflow-y-auto",
  )!;
  Object.defineProperty(view, "scrollHeight", { value: below });
  fireEvent.scroll(view);
  const before = scrolled.length;

  await act(async () => void fireEvent.click(button));

  expect(screen.getByLabelText("Paste the code")).toBeDefined();
  expect(scrolled.length > before).toBe(follows);
});

test.each([
  ["stays at the end as a later part makes the chat taller", 0, true],
  ["leaves one who reads above as the chat grows", 500, false],
])("%s", async (_, below, follows) => {
  const scrolled = recordScrolls();
  const grow: (() => void)[] = [];
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private tell: () => void) {}
      observe() {
        grow.push(this.tell);
      }
      disconnect() {}
      unobserve() {}
    },
  );
  openPlaced({
    conversation: async () => [entry({ body: "Plan the launch" })],
  });
  const view = (await screen.findByText("Plan the launch")).closest(
    ".overflow-y-auto",
  )!;
  Object.defineProperty(view, "scrollHeight", { value: below });
  fireEvent.scroll(view);
  const before = scrolled.length;

  act(() => grow.forEach((tell) => tell()));

  expect(scrolled.length > before).toBe(follows);
});

test("draws what a message quotes on it, and nothing on the answer", async () => {
  openPlaced({
    conversation: async () => [
      asked("1", "report"),
      replied("2", "1"),
      asked("3", "why?", { repliedTo: "2" }),
      replied("4", "3"),
    ],
  });
  await screen.findByText("why?");

  // Once as the answer itself and once as the quote of it.
  expect(screen.getAllByText("done", { exact: false })).toHaveLength(3);
  expect(screen.getAllByText("report", { exact: false })).toHaveLength(1);
});

test("quotes the message chosen to reply to, and sends it with the next one", async () => {
  const send = vi.fn(async () => {});
  openPlaced({
    send,
    conversation: async () => [asked("1", "report"), replied("2", "1")],
  });
  await screen.findByText("done");

  // The answer is not drawn as a quote of what it answers.
  expect(screen.queryByRole("button", { name: "Do not reply" })).toBeNull();
  fireEvent.click(screen.getAllByRole("button", { name: "Reply" })[1]);
  fireEvent.click(screen.getByRole("button", { name: "Do not reply" }));
  expect(screen.queryByRole("button", { name: "Do not reply" })).toBeNull();
  fireEvent.click(screen.getAllByRole("button", { name: "Reply" })[1]);
  fireEvent.change(screen.getByLabelText(`Message to ${placed.name}`), {
    target: { value: "why?" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(send).toHaveBeenCalledWith(placed.grn, "why?", "2"),
  );
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Do not reply" })).toBeNull(),
  );
});

test("draws a quote in plain words, and keeps it once its message is no longer read", async () => {
  const send = vi.fn(async () => {});
  let said = [asked("1", "**sales** `rose`")];
  openPlaced({ send, conversation: async () => said });
  fireEvent.click(await screen.findByRole("button", { name: "Reply" }));
  expect(screen.getByText("sales rose")).toBeDefined();

  said = [asked("9", "later", { repliedTo: "0" })];
  await screen.findByText("later", {}, { timeout: 4_000 });
  // What the server does not say is only that this is a reply.
  expect(screen.getAllByText("Reply", { selector: "span" })).toHaveLength(1);
  expect(screen.getByText("sales rose")).toBeDefined();
  fireEvent.change(screen.getByLabelText(`Message to ${placed.name}`), {
    target: { value: "why?" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(send).toHaveBeenCalledWith(placed.grn, "why?", "1"),
  );
});

test("another chat finds the open panel at its first view, and attached files download", async () => {
  const messageFile = vi.fn(async () => ({
    name: "rows.csv",
    type: "text/csv",
    data: btoa("a"),
  }));
  const saved: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    saved.push(this.download);
  });
  URL.createObjectURL = () => "blob:x";
  URL.revokeObjectURL = () => {};
  const bea = { ...ada, id: "bea", name: "Bea" };
  const core = hubOf({
    participants: async () => [ada, bea, owner],
    messageFile,
    conversation: async () => [
      { ...asked("1", "report"), files: [{ name: "rows.csv" }] as never },
    ],
  });
  const chatOf = (participant: string) => (
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => <p>settings of the bot</p>}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={core}
      opened={{ participant, message: "" }}
    />
  );
  const { rerender } = render(chatOf("ada"));

  fireEvent.click(await screen.findByRole("button", { name: "rows.csv" }));
  await waitFor(() => expect(saved).toEqual(["rows.csv"]));
  expect(messageFile).toHaveBeenCalledWith("1", 0);

  fireEvent.click(screen.getByRole("button", { name: "This chat" }));
  fireEvent.click(screen.getByRole("button", { name: "Settings of Ada" }));
  expect(screen.getByText("settings of the bot")).toBeDefined();
  rerender(chatOf("bea"));

  expect(
    await screen.findByRole("button", { name: "Settings of Bea" }),
  ).toBeDefined();
  expect(screen.queryByText("settings of the bot")).toBeNull();
});

test("offers what to say next after the last answer, and Tab puts it in the box unsent", async () => {
  const send = vi.fn(async () => {});
  openPlaced({
    send,
    conversation: async () => [
      asked("1", "report"),
      { ...replied("2", "1"), suggestion: "run the tests" },
    ],
  });

  const box = await screen.findByRole<HTMLTextAreaElement>("textbox", {
    name: `Message to ${placed.name}`,
  });
  await waitFor(() => expect(box.placeholder).toBe("run the tests"));
  fireEvent.keyDown(box, { key: "Tab" });

  expect(box.value).toBe("run the tests");
  expect(send).not.toHaveBeenCalled();
});

test("puts a bot's files under its words, over the time and the actions", async () => {
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={hubOf({
        participants: async () => [ada, owner],
        conversation: async () => [
          entry({
            id: "2",
            sender: "ada",
            recipient: "owner",
            body: "Here it is",
            files: [{ name: "rows.csv" }] as never,
          }),
        ],
      })}
      opened={{ participant: "ada", message: "" }}
    />,
  );

  const file = await screen.findByRole("button", { name: "rows.csv" });
  const sent = document.querySelector("time")!;

  expect(
    file.compareDocumentPosition(sent) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});

test("says a server not reached in one line with one retry, and only the retry where a notice says it", async () => {
  const gone = async () => {
    throw new Error("Couldn’t reach garam.sh.");
  };
  const core = hubOf({ conversations: gone, listBots: gone });
  const chat = (toldUnreached: boolean) => (
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={core}
      toldUnreached={toldUnreached}
    />
  );
  const { rerender } = render(chat(false));

  await waitFor(() =>
    expect(screen.getAllByRole("alert").map((one) => one.textContent)).toEqual([
      "Couldn’t reach garam.sh.",
    ]),
  );
  expect(screen.getAllByRole("button", { name: "Try again" })).toHaveLength(1);

  rerender(chat(true));

  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.getAllByRole("button", { name: "Try again" })).toHaveLength(1);
});

// A chat whose latest page keeps its length as a message arrives, as a
// cluster's does.
test.each([
  ["follows a new reply from the end", 0, true],
  ["leaves one who reads above, and says a new reply came", 500, false],
])("%s", async (_, below, follows) => {
  const scrolled = recordScrolls();
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let said = [entry({ id: "1", body: "Plan the launch" })];
  openPlaced({ conversation: async () => said });
  const view = (await screen.findByText("Plan the launch")).closest(
    ".overflow-y-auto",
  )!;
  Object.defineProperty(view, "scrollHeight", { value: below });
  fireEvent.scroll(view);
  const before = scrolled.length;

  said = [{ ...replied("2", "1"), body: "Done" }];
  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(screen.getByText("Done")).toBeDefined();
  expect(scrolled.length > before).toBe(follows);
  const mark = screen.queryByRole("button", { name: "New reply" });
  expect(!!mark).toBe(!follows);

  if (mark) {
    fireEvent.click(mark);
    expect(scrolled.length > before).toBe(true);
    expect(screen.queryByRole("button", { name: "New reply" })).toBeNull();
  }
});

test("says a bot kept refused its session did not start, with a retry and help", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const restart = vi.fn(async () => {});
  const open = vi.fn();
  render(
    <HelpOpener.Provider value={open}>
      <Chat
        finding={false}
        setFinding={() => {}}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={hubOf({
          restart,
          listBots: async () =>
            ({
              state: ListingState.ListingRead,
              bots: [
                {
                  ...placeBot("ada", false),
                  available: {
                    status: "False",
                    reason: "AdapterUnavailable",
                    message: "",
                    since: "2026-12-20T09:00:00Z",
                  },
                },
              ],
              detail: "",
            }) as Listing,
        })}
        opened={{ participant: "ada", message: "" }}
      />
    </HelpOpener.Provider>,
  );
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  await act(() => vi.advanceTimersByTimeAsync(5_000));
  // A slow start passes through the same state.
  expect(screen.queryByText("The Ada bot couldn’t start.")).toBeNull();

  await act(() => vi.advanceTimersByTimeAsync(30_000));

  expect(screen.getByText("The Ada bot couldn’t start.")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Get help" }));
  expect(open).toHaveBeenCalledWith("bot-stuck");
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  });
  expect(restart).toHaveBeenCalledWith("ada");
  expect(screen.queryByText("The Ada bot couldn’t start.")).toBeNull();
});
