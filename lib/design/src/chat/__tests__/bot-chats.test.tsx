// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type BotChat, type BotChatsProps, listedChats } from "../bot-chats";
import { ChatList, type ChatListWords, type ListedChat } from "../list";

afterEach(cleanup);

// The list's words are text but for those that take a value.
const text = (name: string) => name;
const words = new Proxy({} as ChatListWords, {
  get: (_, key) => {
    const name = String(key);
    return ["more", "unread", "picked", "deleteTitle"].includes(name)
      ? (value: unknown) => `${name} ${value}`
      : text(name);
  },
});

const one = (id: string, minute: number, over: Partial<BotChat> = {}) => ({
  id,
  name: id,
  own: id,
  at: new Date(Date.UTC(2026, 11, 1, 9, minute)).toISOString(),
  when: `${minute}`,
  ...over,
});

const bot = (chats?: BotChat[]): ListedChat => ({
  id: "roa",
  name: "로아",
  face: null,
  unread: 0,
  when: "14:00",
  own: "로아",
  under: (doing) => doing ?? "내 봇",
  chats,
});

function list(chats?: BotChat[], open?: string) {
  const port = {
    rename: vi.fn(async () => {}),
    archive: vi.fn(async () => {}),
    remove: vi.fn(async () => {}),
    removeLine: () => "line",
  };
  const newChat = vi.fn();
  const all = vi.fn();
  const botChats: BotChatsProps<ListedChat> = {
    open,
    port,
    newChat,
    all,
    words: {
      count: (n) => `count ${n}`,
      all: (n) => `all ${n}`,
      newChat: (name) => `new ${name}`,
      fold: (name, isOpen, waiting) =>
        `fold ${name} ${isOpen}${waiting ? " waiting" : ""}`,
      list: (name) => `chats of ${name}`,
      working: "working",
      yours: "yours",
    },
    row: (_, chat, { children, current }) => (
      <button aria-current={current || undefined} data-chat={chat.id}>
        {children}
      </button>
    ),
  };
  render(
    <ChatList
      chats={[bot(chats)]}
      words={words}
      port={{
        rename: async () => {},
        archive: async () => {},
        remove: async () => ({ left: [] }),
        removeLine: () => "",
      }}
      row={(_, { children, current }) => (
        <button aria-current={current || undefined}>{children}</button>
      )}
      botChats={botChats}
    />,
  );
  return { port, newChat, all };
}

const button = (name: string | RegExp) => screen.getByRole("button", { name });
const absent = (name: string | RegExp) =>
  expect(screen.queryByRole("button", { name })).toBeNull();
const rows = () =>
  [...document.querySelectorAll("[data-chat]")].map((row) =>
    row.getAttribute("data-chat"),
  );
const press = (name: string) =>
  fireEvent.pointerDown(button(name), { button: 0, pointerType: "mouse" });

describe("a bot in the chat list", () => {
  test.each([
    ["with no chats given", undefined],
    ["with one", [one("a", 1)]],
    [
      "with one and an archived one",
      [one("a", 1), one("b", 2, { archived: true })],
    ],
  ])("is its one chat %s", (_, chats) => {
    list(chats);
    absent(/^fold/);
    expect(button("more 로아")).toBeTruthy();
    expect(screen.getByText("내 봇")).toBeTruthy();
  });

  test("with two says how many while folded, and that one waits", () => {
    list([one("a", 1), one("b", 2, { state: "yours" })]);
    expect(screen.getByText("count 2")).toBeTruthy();
    // What is done to a chat is done to each, not to the bot.
    absent("more 로아");
    expect(button("fold 로아 false waiting")).toBeTruthy();
    absent("new 로아");
  });

  test("opens on its chats, the latest first, and starts a new one", () => {
    const { newChat } = list([one("a", 1), one("b", 2)]);
    fireEvent.click(button("fold 로아 false"));
    expect(rows()).toEqual(["b", "a"]);
    expect(screen.getByText("내 봇")).toBeTruthy();
    fireEvent.click(button("new 로아"));
    expect(newChat).toHaveBeenCalledTimes(1);
    fireEvent.click(button("fold 로아 true"));
    expect(rows()).toEqual([]);
  });

  test("starts open on the chat on screen, which is marked among them", () => {
    list([one("a", 1), one("b", 2)], "a");
    expect(
      document
        .querySelector('[aria-current="true"]')
        ?.getAttribute("data-chat"),
    ).toBe("a");
  });

  test("offers every chat once there are more than it lists", () => {
    const { all } = list([1, 2, 3, 4, 5].map((n) => one(`c${n}`, n)));
    fireEvent.click(button("fold 로아 false"));
    expect(rows()).toHaveLength(4);
    fireEvent.click(button("all 5"));
    expect(all).toHaveBeenCalledTimes(1);
  });

  test("renames, archives and deletes one chat from its menu", async () => {
    const { port } = list([one("a", 1), one("b", 2)], "a");
    press("more a");
    expect(screen.queryByRole("menuitem", { name: "select" })).toBeNull();
    fireEvent.click(screen.getByRole("menuitem", { name: "archive" }));
    expect(port.archive).toHaveBeenCalledWith(
      expect.objectContaining({ id: "a" }),
      true,
    );
    press("more b");
    fireEvent.click(screen.getByRole("menuitem", { name: "remove" }));
    expect(port.remove).not.toHaveBeenCalled();
    fireEvent.click(button("remove"));
    await waitFor(() =>
      expect(port.remove).toHaveBeenCalledWith(
        expect.objectContaining({ id: "b" }),
      ),
    );
  });

  test("opens the same menu on a right click", () => {
    list([one("a", 1), one("b", 2)], "a");
    fireEvent.contextMenu(screen.getByText("b"));
    expect(screen.getByRole("menuitem", { name: "rename" })).toBeTruthy();
  });
});

describe("the chats the menu lists", () => {
  const ids = (chats: BotChat[], open?: string) =>
    listedChats(chats, open).map((chat) => chat.id);

  test("keeps the waiting, the open and the working, shown latest first", () => {
    const chats = [
      one("working", 1, { state: "working" }),
      one("yours", 2, { state: "yours" }),
      one("open", 3),
      one("d", 4),
      one("e", 5),
      one("f", 6),
    ];
    expect(ids(chats, "open")).toEqual(["f", "open", "yours", "working"]);
  });

  test("puts the waiting before the open and the open before the working", () => {
    const chats = [
      one("open", 1),
      ...[2, 3, 4, 5].map((n) => one(`y${n}`, n, { state: "yours" })),
      one("w", 9, { state: "working" }),
    ];
    expect(ids(chats, "open")).toEqual(["y5", "y4", "y3", "y2"]);
    expect(
      ids(
        chats.filter((chat) => chat.id !== "y2"),
        "open",
      ),
    ).toEqual(["y5", "y4", "y3", "open"]);
  });
});
