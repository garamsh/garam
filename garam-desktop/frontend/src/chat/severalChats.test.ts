import { expect, test } from "vitest";

import type { Conversation } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { chatsByBot, openChat, rowChats, rowOf } from "./severalChats";

const chat = (id: string, minute: number, over: Partial<Conversation> = {}) =>
  ({
    chat: id,
    with: "ada",
    unread: 1,
    name: "",
    archived: false,
    last: { id: `m${minute}`, sentAt: `2026-12-11T10:0${minute}:00Z` },
    ...over,
  }) as Conversation;

test("a bot's row says the latest of its chats and counts what is unread in them", () => {
  const chats = [
    chat("ada", 1, { name: "Shop" }),
    chat("c2", 3),
    chat("c3", 5, { archived: true, unread: 7 }),
  ];

  expect([...chatsByBot(chats).keys()]).toEqual(["ada"]);
  expect(rowOf(chats)).toEqual({
    last: chats[1].last,
    unread: 2,
    name: "Shop",
    archived: false,
  });
  expect(rowOf([chats[2]]).archived).toBe(true);
});

test("the chosen chat opens while it is kept, else the first, else the latest left", () => {
  const first = chat("ada", 1);
  const further = chat("c2", 3);

  expect(openChat("ada", [first, further], "c2")).toBe("c2");
  expect(openChat("ada", [first, further], "gone")).toBe("ada");
  expect(openChat("ada", [further], undefined)).toBe("c2");
  expect(openChat("ada", [], undefined)).toBe("ada");
});

test("an archived chat opens only where it was chosen or nothing else is left", () => {
  const chats = [
    chat("ada", 1, { archived: true }),
    chat("c2", 3),
    chat("c3", 2),
  ];

  expect(openChat("ada", chats)).toBe("c2");
  expect(openChat("ada", chats, "ada")).toBe("ada");
});

test("a bot's own row acts on the chat it stands for, and deleting it leaves the archived", () => {
  const chats = [chat("ada", 1, { archived: true }), chat("c2", 3)];

  expect(rowChats("ada", chats, "rename")).toEqual(["c2"]);
  expect(rowChats("ada", chats, "archive")).toEqual(["c2"]);
  expect(rowChats("ada", chats, "delete")).toEqual(["c2"]);
  expect(rowChats("ada", chats, "unarchive")).toEqual(["ada"]);
  expect(rowChats("bo", undefined, "delete")).toEqual(["bo"]);
});
