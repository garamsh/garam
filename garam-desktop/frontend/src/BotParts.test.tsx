import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { BotChat } from "./BotChat";
import { BotMemory } from "./BotMemory";
import { BotWork } from "./BotWork";
import { DeleteDialog } from "./DeleteDialog";
import { type Automation, Every, EventKind, type HubCore } from "./hub";
import { type Bot, Fault, MemoryState } from "./place";
import { stubCore } from "./stubCore";
import { stubHub } from "./stubHub";

afterEach(cleanup);

Element.prototype.scrollIntoView = () => {};

const AT = "2026-12-05T14:02:00";

const bot: Bot = {
  name: "ada",
  owner: "",
  origin: Origin.OriginFile,
  revision: "",
  role: "",
  stopped: false,
  stopping: false,
  available: { status: "True", reason: "Available", since: AT },
  fault: Fault.NoFault,
  activity: {
    current: { summary: "Reviewing PR #412", startedAt: AT },
    finished: [],
  },
};

const event = (id: string, at: string, over: object) => ({
  id,
  kind: EventKind.EventToolUse,
  sender: "ada",
  task: "",
  at,
  ...over,
});

const mail: Automation = {
  id: "a1",
  spec: {
    bot: "ada",
    schedule: { every: Every.EveryDay, interval: 0, at: "09:00", days: null },
    on: true,
    when: { scope: "org", senders: null, contains: null },
    allow: { tools: null, outputs: ["mail"] },
  },
  instruction: "Summarise the mail",
  status: { lastFiredAt: null, nextAt: "2026-12-14T09:00:00", error: "" },
};

function work(over: Partial<HubCore>, current = bot) {
  const quote = vi.fn();
  const core = { ...stubHub, ...over } as HubCore;
  render(
    <BotWork core={core} bot={current} quote={quote} openLink={() => {}} />,
  );
  return quote;
}

test("holds the work's place while it is read, then says in one line that nothing is in hand", async () => {
  let answer = (_: never[]) => {};
  work(
    {
      waiting: () =>
        new Promise((resolve) => {
          answer = resolve;
        }),
    },
    { ...bot, activity: { finished: [] } },
  );

  expect(screen.getByRole("status").getAttribute("aria-busy")).toBe("true");
  await act(async () => answer([]));
  expect(screen.queryByRole("status")).toBeNull();
  expect(screen.getByText("Nothing in hand.")).toBeDefined();
  expect(screen.queryByRole("region", { name: "In progress" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Up next" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Done" })).toBeNull();
});

test("unfolds the steps of the task in hand, only those since it began", async () => {
  work({
    conversationEvents: async () =>
      [
        event("1", "2026-12-05T13:00:00", { tool: "Old" }),
        event("2", "2026-12-05T14:03:00", { tool: "Read" }),
        event("3", "2026-12-05T14:04:00", {
          kind: EventKind.EventAnswer,
          sender: "reviewer",
          body: "Looks fine",
        }),
      ] as never,
  });

  const task = await screen.findByRole("button", {
    name: /^Reviewing PR #412/,
  });
  expect(screen.queryByRole("list", { name: /steps/ })).toBeNull();
  fireEvent.click(task);

  const steps = within(await screen.findByRole("list", { name: "2 steps" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);
  expect(steps).toHaveLength(2);
  expect(steps[0]).toContain("Read");
  expect(steps[1]).toContain("Looks fine");
});

test("lists a running subagent beside the task in hand and unfolds the tools it called", async () => {
  work(
    {},
    {
      ...bot,
      activity: {
        ...bot.activity,
        items: [
          {
            id: "i-1",
            summary: "Subagent Explore",
            state: "running",
            startedAt: AT,
            steps: ["Grep", "Read", "Grep"],
          },
        ],
      },
    },
  );

  const progress = await screen.findByRole("region", { name: "In progress" });
  const item = within(progress).getByRole("button", {
    name: /^Subagent Explore/,
  });
  // Control: the task in hand is still listed beside it.
  expect(
    within(progress).getByRole("button", { name: /^Reviewing PR #412/ }),
  ).toBeDefined();
  expect(screen.queryByRole("list", { name: "3 steps" })).toBeNull();
  fireEvent.click(item);

  const steps = within(screen.getByRole("list", { name: "3 steps" }))
    .getAllByRole("listitem")
    .map((step) => step.textContent);
  expect(steps).toEqual(["Used Grep", "Used Read", "Used Grep"]);
  expect(screen.queryByRole("region", { name: "Done" })).toBeNull();
});

test("lists an ended subagent in Done with the finished tasks, newest first", async () => {
  work(
    {},
    {
      ...bot,
      activity: {
        finished: [
          {
            summary: "Reviewed PR #411",
            finishedAt: "2026-12-05T13:00:00",
            outcome: "done",
          },
        ],
        items: [
          {
            id: "i-1",
            summary: "Subagent Explore",
            state: "failed",
            startedAt: "2026-12-05T13:10:00",
            endedAt: "2026-12-05T13:20:00",
          },
        ],
      },
    },
  );

  const done = await screen.findByRole("region", { name: "Done" });
  const lines = within(done)
    .getAllByRole("listitem")
    .map((line) => line.textContent);
  expect(lines).toHaveLength(2);
  expect(lines[0]).toContain("Subagent Explore");
  expect(lines[0]).toContain("Failed");
  expect(lines[1]).toContain("Reviewed PR #411");
  expect(screen.queryByRole("region", { name: "In progress" })).toBeNull();
});

test("lists what an automation does next, and quotes an item", async () => {
  const quote = work({
    automations: async () => [
      mail,
      {
        ...mail,
        id: "a2",
        spec: { ...mail.spec, bot: "other" },
        instruction: "Not mine",
      },
      {
        ...mail,
        id: "a3",
        spec: { ...mail.spec, on: false },
        status: { ...mail.status, nextAt: null },
        instruction: "Off",
      },
    ],
  });

  const next = await screen.findByRole("region", { name: "Up next" });
  expect(
    within(next)
      .getAllByRole("listitem")
      .map((item) => item.textContent),
  ).toHaveLength(1);
  fireEvent.click(
    within(next).getByRole("button", {
      name: "Quote in the chat: Summarise the mail",
    }),
  );

  expect(quote).toHaveBeenCalledWith("Summarise the mail");
});

test("says where the work could not be read", async () => {
  work({
    conversationEvents: async () => {
      throw new Error("hub down");
    },
  });

  expect((await screen.findByRole("alert")).textContent).toContain("hub down");
});

function chat(over: Partial<HubCore>) {
  const core = { ...stubCore(), ...over } as never;
  function Host() {
    const [draft, setDraft] = useState("");
    return <BotChat core={core} bot="ada" draft={draft} setDraft={setDraft} />;
  }
  render(<Host />);
  return screen.getByRole("textbox", { name: "Message ada" });
}

test("shows the bot's face and one short line before anything is said", async () => {
  chat({ conversation: async () => [] });
  const pane = screen.getByRole("region", { name: /ada/ });

  expect(await within(pane).findByText("Nothing said yet.")).toBeDefined();
  expect(pane.querySelector('[data-slot="bot-avatar"]')).not.toBeNull();
});

test("sends on Enter, keeps the line on Shift+Enter, and empties the box", async () => {
  const send = vi.fn(async () => {});
  const box = chat({ send });

  fireEvent.change(box, { target: { value: "hello" } });
  fireEvent.keyDown(box, { key: "Enter", shiftKey: true });
  expect(send).not.toHaveBeenCalled();
  fireEvent.keyDown(box, { key: "Enter" });

  expect(send).toHaveBeenCalledWith("ada", "hello");
  await waitFor(() => expect((box as HTMLTextAreaElement).value).toBe(""));
});

test("sends nothing for an empty box, and says why a send failed", async () => {
  const send = vi.fn(async () => {
    throw new Error("offline");
  });
  const box = chat({ send });

  expect(
    screen.getByRole<HTMLButtonElement>("button", { name: "Send" }).disabled,
  ).toBe(true);
  fireEvent.change(box, { target: { value: "hi" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));

  expect((await screen.findByRole("alert")).textContent).toContain("offline");
  expect((box as HTMLTextAreaElement).value).toBe("hi");
});

test("lists the memory lines, or says there is none, or why it failed", async () => {
  const core = (
    state: MemoryState,
    lines: { number: number; text: string }[],
  ) =>
    ({
      ...stubCore(),
      memory: async () => ({ state, lines, files: [], detail: "unreadable" }),
    }) as never;

  const first = render(
    <BotMemory
      core={core(MemoryState.MemoryRead, [{ number: 1, text: "Likes tea" }])}
      bot="ada"
    />,
  );
  expect(await screen.findByText("Likes tea")).toBeDefined();
  first.unmount();

  const second = render(
    <BotMemory core={core(MemoryState.MemoryRead, [])} bot="ada" />,
  );
  expect(await screen.findByText("Nothing remembered yet")).toBeDefined();
  second.unmount();

  render(<BotMemory core={core(MemoryState.MemoryForbidden, [])} bot="ada" />);
  expect((await screen.findByRole("alert")).textContent).toContain(
    "You may not read this bot’s memory.",
  );
});

test("deletes after asking, and says an old daemon cannot wait", async () => {
  const close = vi.fn();
  const remove = vi.fn(async () => false);
  render(<DeleteDialog bot={bot} now={0} remove={remove} close={close} />);

  fireEvent.click(screen.getByRole("button", { name: "Delete ada" }));

  expect(remove).toHaveBeenCalled();
  expect((await screen.findByRole("alert")).textContent).toContain("old");
  expect(close).not.toHaveBeenCalled();

  remove.mockResolvedValueOnce(true);
  fireEvent.click(screen.getByRole("button", { name: "Delete ada" }));
  await waitFor(() => expect(close).toHaveBeenCalled());
});

test("lists the tasks that wait in the hub before the automations", async () => {
  work({
    waiting: async () => [{ id: "m1", body: "Check the build" }] as never,
    automations: async () => [mail],
  });

  const next = await screen.findByRole("region", { name: "Up next" });
  await waitFor(() =>
    expect(
      within(next)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toHaveLength(2),
  );
  const items = within(next).getAllByRole("listitem");
  expect(items[0].textContent).toBe("Check the build");
  expect(items[1].textContent).toContain("Summarise the mail");
});

test("words the day an automation fires as Today or Tomorrow", async () => {
  const at = (days: number) => {
    const day = new Date();
    day.setDate(day.getDate() + days);
    day.setHours(9, 0, 0, 0);
    return day.toISOString();
  };
  work({
    automations: async () => [
      {
        ...mail,
        id: "t",
        instruction: "Soon",
        status: { ...mail.status, nextAt: at(0) },
      },
      {
        ...mail,
        id: "u",
        instruction: "Later",
        status: { ...mail.status, nextAt: at(1) },
      },
    ],
  });

  const next = await screen.findByRole("region", { name: "Up next" });
  await waitFor(() =>
    expect(within(next).getAllByRole("listitem")).toHaveLength(2),
  );
  const [soon, later] = within(next).getAllByRole("listitem");
  expect(soon.textContent).toContain("Today");
  expect(later.textContent).toContain("Tomorrow");
});

test("shows a registered bot's served messaging tools as steps", async () => {
  work({
    conversationEvents: async () =>
      [event("1", "2026-12-05T14:03:00", { tool: "send_chat" })] as never,
  });

  fireEvent.click(await screen.findByRole("button", { name: /^Reviewing/ }));

  expect(
    (await screen.findByRole("list", { name: "1 steps" })).textContent,
  ).toContain("send_chat");
});

test("forgets a memory line, and says why it could not", async () => {
  const forgetMemory = vi.fn(async () => ({
    state: MemoryState.MemoryChanged,
  }));
  const core = {
    ...stubCore(),
    memory: async () => ({
      state: MemoryState.MemoryRead,
      file: "MEMORY.md",
      lines: [{ number: 3, text: "Likes tea" }],
      files: [],
    }),
    forgetMemory,
  } as never;
  render(<BotMemory core={core} bot="ada" />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Forget: Likes tea" }),
  );

  expect(forgetMemory).toHaveBeenCalledWith("ada", "MEMORY.md", 3, "Likes tea");
  expect((await screen.findByRole("alert")).textContent).toContain(
    "The line changed meanwhile",
  );
});
