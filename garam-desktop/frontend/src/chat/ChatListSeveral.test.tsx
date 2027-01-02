import type { BotChat } from "@garam/design/chat/bot-chats";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { ChatList, type SeveralChats } from "./ChatList";

afterEach(cleanup);

const bot = (id: string, name: string) => ({
  id,
  name,
  kind: Kind.KindBot,
  role: "",
  look: "",
});
const ada = bot("ada", "Ada");

const chat = (id: string, over: Partial<BotChat> = {}): BotChat => ({
  id,
  name: id,
  own: id,
  at: "2026-12-11T10:00:00Z",
  when: "10:00",
  ...over,
});

function list(chats: BotChat[], over: Partial<SeveralChats> = {}) {
  const several: SeveralChats = {
    chats: new Map([["ada", chats]]),
    port: {
      rename: vi.fn(async () => {}),
      archive: vi.fn(async () => {}),
      remove: vi.fn(async () => {}),
      removeLine: () => "",
    },
    choose: vi.fn(),
    newChat: vi.fn(),
    all: vi.fn(),
    ...over,
  };
  const choose = vi.fn();
  render(
    <ChatList
      chats={[ada]}
      archived={[]}
      everyone={[ada]}
      manage={{
        rename: async () => undefined,
        archive: async () => undefined,
        remove: async () => ({ left: [] }) as never,
      }}
      unread={new Map()}
      rows={new Map()}
      choose={choose}
      reading={false}
      several={several}
    />,
  );
  return { several, choose };
}

test("a bot with one chat stays a row of its own", () => {
  list([chat("only")]);

  expect(screen.queryByRole("button", { name: /chats of Ada/i })).toBeNull();
  expect(screen.queryByText("only")).toBeNull();
});

test("a bot with two opens on them, and each and a new one is asked for by its bot", () => {
  const { several, choose } = list([
    chat("Budget", { state: "yours" }),
    chat("Trip"),
  ]);
  screen.getByText("2 chats");

  fireEvent.click(
    screen.getByRole("button", {
      name: "Show the chats of Ada, one waits for you",
    }),
  );
  const rows = screen.getByRole("list", { name: "Chats of Ada" });
  within(rows).getByText("Waiting for you");
  fireEvent.click(within(rows).getByText("Trip"));
  fireEvent.click(screen.getByRole("button", { name: "New chat with Ada" }));

  expect(several.choose).toHaveBeenCalledWith(ada, "Trip");
  expect(several.newChat).toHaveBeenCalledWith(ada);
  expect(choose).not.toHaveBeenCalled();
});

test("no new chat is offered where none can be begun", () => {
  list([chat("Budget"), chat("Trip")], { newChat: undefined });

  fireEvent.click(
    screen.getByRole("button", { name: "Show the chats of Ada" }),
  );

  expect(
    screen.queryByRole("button", { name: "New chat with Ada" }),
  ).toBeNull();
});
