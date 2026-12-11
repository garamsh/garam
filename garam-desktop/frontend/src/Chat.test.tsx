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
import { Chat } from "./Chat";
import {
  type Entry,
  type HubCore,
  Kind,
  type Participant,
  TaskState,
} from "./hub";
import { stubHub } from "./stubHub";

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
});

const owner = who("owner", Kind.KindPerson, "Sam");
const ada = who("ada", Kind.KindBot, "Ada");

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

const hubOf = (over: Partial<HubCore>): HubCore => ({
  ...stubHub,
  participants: async () => [ada, owner],
  ...over,
});

test("lists everybody without saying which is a bot", async () => {
  render(<Chat core={hubOf({})} />);

  const list = await screen.findByRole("list", { name: "Participants" });

  expect([...list.children].map((row) => row.textContent)).toEqual([
    "Ada",
    "SamYou",
  ]);
});

test("creates a bot from a name and a SOUL and opens its chat", async () => {
  const createBot = vi.fn(async () => ada);
  render(<Chat core={hubOf({ createBot })} />);

  fireEvent.click(screen.getByRole("button", { name: "New bot" }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Ada" },
  });
  fireEvent.change(screen.getByLabelText("SOUL"), {
    target: { value: "A reviewer." },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create bot" }));

  expect(await screen.findByRole("heading", { name: "Ada" })).toBeDefined();
  expect(createBot).toHaveBeenCalledWith({
    name: "Ada",
    soul: "A reviewer.",
    role: "",
    harness: "",
    internet: null,
    size: "",
    sessionFiles: false,
  });
});

test("keeps the form and says why a bot was not created", async () => {
  const createBot = async () => {
    throw new Error("the daemon cannot be asked now");
  };
  render(<Chat core={hubOf({ createBot })} />);

  fireEvent.click(screen.getByRole("button", { name: "New bot" }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Ada" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create bot" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t create the bot: the daemon cannot be asked now",
  );
  expect(screen.getByRole("button", { name: "Create bot" })).toBeDefined();
});

test("sends a message, waits and shows the reply as it arrives", async () => {
  let said: Entry[] = [];
  const send = vi.fn(async (_bot: string, body: string) => {
    said = [entry({ body, task: TaskState.TaskGiven })];
  });
  render(<Chat core={hubOf({ send, conversation: async () => said })} />);
  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));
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
    }),
  ];
  await act(() => vi.advanceTimersByTimeAsync(2_000));

  expect(screen.getByText("Hi Sam")).toBeDefined();
  expect(screen.queryByRole("status")).toBeNull();
});

test("says which message got no answer", async () => {
  const conversation = async () => [entry({ task: TaskState.TaskFailed })];
  render(<Chat core={hubOf({ conversation })} />);

  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));

  expect(await screen.findByText("Ada couldn’t answer this.")).toBeDefined();
});

test("keeps the draft of a message that was not sent", async () => {
  const send = async () => {
    throw new Error("a message is empty or longer than the daemon takes");
  };
  render(<Chat core={hubOf({ send })} />);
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
  render(<Chat core={hubOf({ send })} />);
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
      core={hubOf({
        participants: async () => [ada, bo, owner],
        conversations,
        conversationBetween,
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Ada" }));
  fireEvent.click(screen.getByRole("button", { name: "With bots" }));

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
    <Chat core={hubOf({})} opened={{ participant: "gone", message: "9" }} />,
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t open the chat with gone: no such bot is here.",
  );
  expect(screen.getByRole("list", { name: "Participants" })).toBeDefined();
});

test("opens a bot created after a click, not the clicked chat again", async () => {
  const bo = who("bo", Kind.KindBot, "Bo");
  let here = [ada, owner];
  const createBot = vi.fn(async () => {
    here = [ada, bo, owner];
    return bo;
  });
  render(
    <Chat
      core={hubOf({ participants: async () => here, createBot })}
      opened={{ participant: "ada", message: "1" }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Back" }));
  fireEvent.click(screen.getByRole("button", { name: "New bot" }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Bo" },
  });
  fireEvent.change(screen.getByLabelText("SOUL"), {
    target: { value: "You help." },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create bot" }));

  expect(await screen.findByLabelText("Message to Bo")).toBeDefined();
  await act(() => Promise.resolve());
  expect(createBot).toHaveBeenCalled();
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Bo");
});
