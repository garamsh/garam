import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { forgetHeld } from "@garam/design/hooks/use-held";
import { type ComponentProps, useState } from "react";
import { afterEach, expect, test, vi } from "vitest";

import {
  Kind as MessageKind,
  State,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import {
  type Bot as PlaceBot,
  ListingState,
  Fault,
  type OpenedChat,
} from "../core/place";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import {
  type Entry,
  type HubCard,
  type HubWork,
  Kind,
  type Participant,
  TaskState,
} from "../core/hub";
import { stubCore } from "../testing/stubCore";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";
import { Chat } from "./Chat";
import { KeptNotices } from "./KeptNotices";
import { atWorkIn } from "./severalChats";
import { useShownChat } from "./shownChat";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const said = (id: string, body: string, hour: number): Entry => ({
  id: `m-${id}`,
  kind: MessageKind.KindChat,
  sender: "ada",
  recipient: "owner",
  group: "",
  body,
  repliedTo: "",
  Card: "",
  sentAt: `2026-12-11T${hour}:00:00Z`,
  state: State.StateSent,
  task: TaskState.$zero,
});

const kept = (chat: string, title: string, hour: number) => ({
  chat,
  with: "ada",
  unread: 0,
  name: "",
  title,
  archived: false,
  last: said(chat, `About ${title}`, hour),
});

function screenOf(
  chats = [kept("ada", "Budget", 11), kept("c2", "Trip", 10)],
  over: Partial<ReturnType<typeof stubCore>> = {},
  opened?: OpenedChat,
  finding = false,
) {
  const hub = {
    conversation: vi.fn(async (chat: string) => [
      said(chat, `Said in ${chat}`, 10),
    ]),
    setChat: vi.fn(async () => {}),
    deleteChat: vi.fn(stubHub.deleteChat),
    sendInChat: vi.fn(async () => {}),
    workersOn: async () => true,
    workers: vi.fn(async () => []),
    newChats: async () => true,
    // The hub lists the chat once it is begun.
    beginChat: vi.fn(async (_bot: string, body: string) => {
      chats.push(kept("c9", body, 12));
      return "c9";
    }),
  };
  // What a toast would take to be on the screen.
  const Shown = () => <output aria-label="shown">{useShownChat()}</output>;
  // The dialog a chat is started from closes as the app closes it.
  const Screen = (
    props: Omit<ComponentProps<typeof Chat>, "finding" | "setFinding">,
  ) => {
    const [open, setOpen] = useState(finding);
    return <Chat {...props} finding={open} setFinding={setOpen} />;
  };
  render(
    <KeptNotices>
      <Shown />
      <Screen
        opened={opened}
        profile={() => null}
        newBot={() => {}}
        signInToClaude={() => {}}
        core={stubCore({
          ...stubHub,
          ...stubOrganization,
          ...stubRegisteredBots,
          ...hub,
          participants: async () => [
            who("ada", Kind.KindBot, "Ada"),
            who("owner", Kind.KindPerson, "Sam"),
          ],
          conversations: async () => chats,
          listBots: async () => ({
            state: ListingState.ListingRead,
            bots: [
              {
                name: "ada",
                owner: "",
                origin: Origin.OriginFile,
                revision: "1",
                role: "",
                harness: "claude-code",
                model: "",
                stopped: false,
                stopping: false,
                activity: { finished: [] },
                fault: Fault.NoFault,
              },
            ],
            detail: "",
            user: "",
            daemonOlder: false,
          }),
          ...over,
        })}
      />
    </KeptNotices>,
  );
  return hub;
}

// The rows of the chats under the bot, opened where they are folded.
async function rows() {
  const fold = await screen.findByRole("button", { name: /the chats of Ada/ });
  if (fold.getAttribute("aria-expanded") === "false") fireEvent.click(fold);
  return screen.findByRole("list", { name: "Chats of Ada" });
}

test("a further chat of a bot is read and sent to by its own name", async () => {
  const hub = screenOf();
  const user = userEvent.setup();
  expect(await screen.findByText("Said in ada")).toBeTruthy();

  await user.click(within(await rows()).getByRole("button", { name: /^Trip/ }));

  expect(await screen.findByText("Said in c2")).toBeTruthy();
  await user.type(await screen.findByRole("textbox"), "Hi{Enter}");
  await waitFor(() => expect(hub.sendInChat).toHaveBeenCalled());
  expect(hub.sendInChat.mock.calls[0].slice(0, 3)).toEqual(["ada", "c2", "Hi"]);
  // The workers shown are those of the chat on screen.
  expect(hub.workers).toHaveBeenLastCalledWith("ada", "c2");
});

test("deleting the chat on screen deletes that one and shows another", async () => {
  const hub = screenOf();
  const user = userEvent.setup();
  await user.click(within(await rows()).getByRole("button", { name: /^Trip/ }));
  await screen.findByText("Said in c2");

  await user.click(
    screen.getByRole("button", { name: "Manage the chat with Trip" }),
  );
  await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
  await user.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Delete",
    }),
  );

  await waitFor(() => expect(hub.deleteChat).toHaveBeenCalledWith("c2"));
  expect(hub.deleteChat).toHaveBeenCalledTimes(1);
  expect(await screen.findByText("Said in ada")).toBeTruthy();
});

test("more chats than the list holds are all listed in the middle, and one opens from there", async () => {
  screenOf([
    kept("ada", "Budget", 15),
    kept("c2", "Trip", 14),
    kept("c3", "Menu", 13),
    kept("c4", "Rota", 12),
    kept("c5", "Gifts", 11),
  ]);
  const user = userEvent.setup();
  await rows();

  await user.click(screen.getByRole("button", { name: "See all 5 chats" }));

  expect(
    await screen.findByRole("searchbox", { name: "Search chats" }),
  ).toBeTruthy();
  await user.click(await screen.findByRole("button", { name: /^Gifts/ }));
  expect(await screen.findByText("Said in c5")).toBeTruthy();
});

// Deletes the chat called Trip by its row's menu.
async function deleteTrip(user: ReturnType<typeof userEvent.setup>) {
  await rows();
  await user.click(
    screen.getByRole("button", { name: "Manage the chat with Trip" }),
  );
  await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
  await user.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Delete",
    }),
  );
}

test("says what stayed of one of several chats deleted", async () => {
  screenOf(undefined, {
    deleteChat: async () => ({
      keptBy: "Codex",
      missing: "",
      retries: false,
      botRemoved: false,
    }),
  });

  await deleteTrip(userEvent.setup());

  expect(
    await screen.findByRole("alertdialog", { name: "Chat deleted" }),
  ).toHaveProperty("textContent", expect.stringContaining("Codex"));
});

test("shows no card another chat of the bot was asked in", async () => {
  // Neither names a turn, so a chat that did not ask which chat each is
  // in would draw both under the bot's words.
  const card = (chat: string, asks: string) =>
    ({
      ID: asks,
      Kind: "choose",
      Message: asks,
      Choices: [{ Const: "0", Title: "Monday", Note: "" }],
      Facts: null,
      Revision: "r1",
      State: "open",
      Answer: null,
      AskedAt: "2026-12-11T10:00:05Z",
      Bot: "ada",
      Task: "",
      RefKind: "",
      Ref: "",
      gone: false,
      unread: false,
      chat,
    }) as unknown as HubCard;
  screenOf(undefined, {
    cards: async () => [card("ada", "Asked here?"), card("c2", "There?")],
  });

  expect(await screen.findByText("Asked here?")).toBeTruthy();
  expect(screen.queryByText("There?")).toBeNull();
});

test("a bot with several chats is not picked with other rows", async () => {
  screenOf(
    [
      kept("ada", "Budget", 11),
      kept("c2", "Trip", 10),
      { ...kept("bo", "Rota", 9), chat: "", with: "bo" },
    ],
    {
      participants: async () => [
        who("ada", Kind.KindBot, "Ada"),
        who("bo", Kind.KindBot, "Bo"),
        who("owner", Kind.KindPerson, "Sam"),
      ],
    },
  );
  const user = userEvent.setup();
  await rows();

  await user.click(
    await screen.findByRole("button", { name: "Manage the chat with Bo" }),
  );
  await user.click(await screen.findByRole("menuitem", { name: "Select" }));

  expect(screen.getAllByRole("checkbox")).toHaveLength(1);
});

test("deleting an archived bot's row asks about every chat it deletes", async () => {
  const hub = screenOf(
    [kept("ada", "Budget", 11), kept("c2", "Trip", 10)].map((one) => ({
      ...one,
      archived: true,
    })),
  );
  const user = userEvent.setup();

  await user.click(await screen.findByRole("button", { name: "Archived" }));
  await user.click(
    await screen.findByRole("button", { name: "Manage the chat with Ada" }),
  );
  await user.click(await screen.findByRole("menuitem", { name: "Delete" }));

  const dialog = await screen.findByRole("alertdialog", {
    name: "Delete 2 chats?",
  });
  await user.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(hub.deleteChat).toHaveBeenCalledTimes(2));
});

test("a clicked notification opens the chat it names, not the one shown first", async () => {
  screenOf(undefined, {}, { participant: "ada", message: "", chat: "c2" });

  expect(await screen.findByText("Said in c2")).toBeTruthy();
  expect(screen.queryByText("Said in ada")).toBeNull();
});

test("a work opens the chat it was done in", async () => {
  const work = { message: "w-1", bot: "ada", chat: "c2" } as HubWork;
  screenOf(
    undefined,
    { works: async () => [work] },
    { participant: "ada", message: "", work: "w-1" },
  );

  expect(await screen.findByText("Said in c2")).toBeTruthy();
  expect(screen.queryByText("Said in ada")).toBeNull();
});

test("a work that is read after the click still opens its chat", async () => {
  const work = { message: "w-1", bot: "ada", chat: "c2" } as HubWork;
  screenOf(
    undefined,
    { works: () => new Promise((done) => setTimeout(done, 300, [work])) },
    { participant: "ada", message: "", work: "w-1" },
  );

  expect(await screen.findByText("Said in c2")).toBeTruthy();
});

test("what a toast is held back for is the chat on the screen", async () => {
  screenOf();
  const user = userEvent.setup();
  await user.click(within(await rows()).getByRole("button", { name: /^Trip/ }));

  await waitFor(() =>
    expect(screen.getByRole("status", { name: "shown" }).textContent).toBe(
      "c2",
    ),
  );
});

const placed = (over: Partial<PlaceBot> = {}, working = false): PlaceBot => ({
  name: "ada",
  owner: "",
  origin: Origin.OriginFile,
  revision: "1",
  role: "",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  activity: {
    finished: [],
    current: working ? ({ id: "t" } as never) : undefined,
  },
  fault: Fault.NoFault,
  available: { status: "True", reason: "", since: "2026-12-11T10:00:00Z" },
  ...over,
});

const running = (chat: string) =>
  ({
    message: `m-${chat}`,
    bot: "ada",
    chat,
    name: `Wait for ${chat}`,
    state: "running",
    startedAt: "2026-12-11T12:00:00Z",
    steps: 0,
  }) as HubWork;

test("the first chat is the bot's to say, a further one its own Bot's", () => {
  const works = [running("c2")];
  const at = (
    chat: string,
    here: PlaceBot | undefined,
    side: PlaceBot | undefined,
    listed: HubWork[] | null = works,
    chats = 2,
  ) =>
    atWorkIn({
      bot: "ada",
      chat,
      chats,
      works: listed ?? undefined,
      here,
      side,
    });
  const idle = placed();
  const busy = placed({}, true);

  expect(at("c2", idle, busy)).toBe(true);
  expect(at("c2", busy, idle)).toBe(false);
  expect(at("c2", idle, placed({ stopped: true }, true))).toBe(false);
  expect(at("c2", idle, placed({ fault: Fault.Unresponsive }, true))).toBe(
    false,
  );
  // A chat that takes turns as its bot has no Bot of its own.
  expect(at("c2", idle, undefined)).toBe(true);
  expect(at("c2", placed({ stopped: true }), undefined)).toBe(false);
  expect(at("c2", idle, undefined, [])).toBe(false);
  expect(at("ada", busy, undefined)).toBe(false);
  expect(at("ada", busy, undefined, [], 1)).toBe(true);
  expect(at("ada", busy, undefined, null)).toBe(true);
  expect(at("ada", idle, busy, [running("ada")])).toBe(false);
});

// The chats of a bot of which the one named works, as the place and the
// hub's works say it.
function workingIn(chat: "ada" | "c2") {
  let works = [running(chat)];
  const stopWork = vi.fn(async () => {
    works = [{ ...works[0], state: "stopped" } as HubWork];
  });
  screenOf(undefined, {
    stopWork,
    works: async () => works,
    chatWorks: async (of: string) => works.filter((one) => one.chat === of),
    workSteps: async () => [],
    listBots: async () => ({
      state: ListingState.ListingRead,
      bots: [placed({}, chat === "ada")],
      chatBots: {
        c2: { of: "ada", state: placed({ name: "chat-1" }, chat === "c2") },
      },
      detail: "",
      user: "",
      daemonOlder: false,
    }),
  });
  return stopWork;
}

const openTrip = async (user: ReturnType<typeof userEvent.setup>) => {
  await user.click(
    within(await rows()).getByRole("button", { name: /^(Working)?Trip/ }),
  );
  await screen.findByText("Said in c2");
};

const stopButton = { name: "Stop this work" };

test("work in a further chat alone is shown there and stopped there", async () => {
  const stopWork = workingIn("c2");
  const user = userEvent.setup();
  await openTrip(user);
  // The face at the chat's head says the bot is at work.
  expect(
    document.querySelector('header [aria-label="Working"]'),
  ).not.toBeNull();

  await user.click(await screen.findByRole("button", stopButton));

  expect(stopWork).toHaveBeenCalledWith("m-c2");
  await waitFor(() =>
    expect(screen.queryByRole("button", stopButton)).toBeNull(),
  );
});

test("work in the first chat alone is not shown in a further one", async () => {
  workingIn("ada");
  const user = userEvent.setup();
  expect(await screen.findByRole("button", stopButton)).toBeTruthy();

  await openTrip(user);

  expect(screen.queryByRole("button", stopButton)).toBeNull();
});

const newInRow = () =>
  screen.findByRole("button", { name: "New chat with Ada" });

test("a new chat of a bot is begun by its first message and then shown", async () => {
  const hub = screenOf();
  const user = userEvent.setup();
  await rows();
  await user.click(await newInRow());
  await waitFor(() => expect(screen.queryByText("Said in ada")).toBeNull());
  expect(hub.beginChat).not.toHaveBeenCalled();

  await user.type(await screen.findByRole("textbox"), "Plan a party{Enter}");

  expect(await screen.findByText("Said in c9")).toBeTruthy();
  expect(hub.beginChat.mock.calls).toEqual([["ada", "Plan a party", []]]);
  expect(hub.sendInChat).not.toHaveBeenCalled();
  expect(hub.conversation).not.toHaveBeenCalledWith("new:ada");
});

test("a new chat left with nothing sent is not come back to", async () => {
  screenOf();
  const user = userEvent.setup();
  await rows();
  await user.click(await newInRow());
  await waitFor(() => expect(screen.queryByText("Said in ada")).toBeNull());

  await user.click(screen.getAllByRole("button", { name: /^Ada/ })[0]);

  expect(await screen.findByText("Said in ada")).toBeTruthy();
});

test("no new chat is offered where the app begins none", async () => {
  screenOf(undefined, { newChats: async () => false });
  await rows();
  expect(
    screen.queryByRole("button", { name: "New chat with Ada" }),
  ).toBeNull();
});

test("a bot picked to chat with has another chat begun where it has one", async () => {
  const hub = screenOf([kept("ada", "Budget", 11)], {}, undefined, true);
  const user = userEvent.setup();
  expect(await screen.findByText("Said in ada")).toBeTruthy();
  const dialog = await screen.findByRole("dialog");
  await user.click(within(dialog).getByRole("radio", { name: /Ada/ }));
  await user.click(within(dialog).getByRole("button", { name: "Start chat" }));
  await waitFor(() => expect(screen.queryByText("Said in ada")).toBeNull());

  await user.type(await screen.findByRole("textbox"), "Again{Enter}");

  await waitFor(() => expect(hub.beginChat).toHaveBeenCalled());
});

test("the list of all of a bot's chats begins a new one", async () => {
  const hub = screenOf(
    ["ada", "c2", "c3", "c4", "c5"].map((id, n) => kept(id, `T${id}`, 11 + n)),
  );
  const user = userEvent.setup();
  await rows();
  await user.click(screen.getByRole("button", { name: "See all 5 chats" }));
  await user.click(await screen.findByRole("button", { name: "New chat" }));

  await user.type(await screen.findByRole("textbox"), "More{Enter}");

  await waitFor(() => expect(hub.beginChat).toHaveBeenCalled());
});

test("a bot picked where the app begins no chat opens the one it has", async () => {
  const hub = screenOf(
    [kept("ada", "Budget", 11)],
    { newChats: async () => false },
    undefined,
    true,
  );
  const user = userEvent.setup();
  const dialog = await screen.findByRole("dialog");
  await user.click(within(dialog).getByRole("radio", { name: /Ada/ }));
  await user.click(within(dialog).getByRole("button", { name: "Start chat" }));

  expect(await screen.findByText("Said in ada")).toBeTruthy();
  await user.type(await screen.findByRole("textbox"), "Again{Enter}");
  expect(hub.beginChat).not.toHaveBeenCalled();
});
