import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotTable } from "../bots/BotTable";
import { ChatList } from "../chat/ChatList";
import type { Participant } from "../core/hub";
import { type Star, StarsContext } from "./stars";

afterEach(cleanup);

const stars = (all: Star[], screen: React.ReactNode) => (
  <StarsContext.Provider
    value={{ all, starred: () => false, toggle: () => {} }}
  >
    {screen}
  </StarsContext.Provider>
);

const one = (id: string) => ({ id, name: id }) as Participant;

const names = (list: HTMLElement) =>
  within(list)
    .getAllByRole("button")
    // Without each row's ⋯, and the line under the name, which says these are the owner's.
    .filter((button) => !button.hasAttribute("aria-haspopup"))
    .map((button) => button.textContent?.replace(/YMy bot$/, ""));

test("lists the starred chats first, one with no chat yet among them, and each once", () => {
  render(
    stars(
      [
        { kind: "chat", id: "Cleo", name: "Cleo" },
        { kind: "chat", id: "Ada", name: "Ada" },
        { kind: "chat", id: "gone", name: "Gone" },
        { kind: "bot", id: "Bo", name: "Bo" },
      ],
      <ChatList
        chats={[one("Ada"), one("Bo")]}
        archived={[]}
        manage={{
          rename: async () => {},
          archive: async () => undefined,
          remove: async () => ({ left: [] }),
        }}
        everyone={[one("Ada"), one("Bo"), one("Cleo")]}
        unread={new Map()}
        choose={vi.fn()}
        reading={false}
        rows={new Map()}
      />,
    ),
  );

  expect(names(screen.getByRole("list", { name: "Favorites" }))).toEqual([
    "CleoStarred",
    "AdaStarred",
  ]);
  expect(names(screen.getByRole("list", { name: "Chats" }))).toEqual(["Bo"]);
});

test("puts the starred bots in a group of their own above the others", () => {
  const row = (name: string) => ({
    id: name,
    name,
    avatar: name,
    word: "Ready",
    dot: null,
    ai: "",
  });
  render(
    stars(
      [{ kind: "bot", id: "b", name: "b" }],
      <BotTable
        title="Bots"
        held={{ org: "", screen: "bots" }}
        rows={[row("a"), row("b")]}
        choose={() => {}}
        core={{
          start: async () => ({ notReconnected: false }),
          daemonStatus: () => new Promise<never>(() => {}),
          stop: async () => ({ afterCurrentUnsupported: false }),
        }}
        changed={() => {}}
        remove={() => {}}
      />,
    ),
  );

  const table = screen.getByRole("table");
  const rows = within(table)
    .getAllByRole("row")
    .map((one) => one.textContent);
  const at = (text: RegExp) => rows.findIndex((one) => text.test(one ?? ""));

  expect(at(/^Favorites$/)).toBeLessThan(at(/^bStarred/));
  expect(at(/^bStarred/)).toBeLessThan(at(/^Others$/));
  expect(at(/^Others$/)).toBeLessThan(at(/^a/));
});
