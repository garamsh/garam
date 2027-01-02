// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { AllChats, type AllChatsWords, type WholeChat } from "../all-chats";

afterEach(cleanup);

const words = new Proxy({} as AllChatsWords, {
  get: (_, key) => {
    const name = String(key);
    return ["more", "deleteTitle"].includes(name)
      ? (value: string) => `${name} ${value}`
      : name;
  },
});

const chat = (
  id: string,
  minute: number,
  over: Partial<WholeChat> = {},
): WholeChat => ({
  id,
  name: id,
  own: id,
  at: new Date(Date.UTC(2026, 11, 1, 9, minute)).toISOString(),
  when: `${minute}`,
  ...over,
});

function all(chats: WholeChat[]) {
  const port = {
    rename: vi.fn(async () => {}),
    archive: vi.fn(async () => {}),
    remove: vi.fn(async () => {}),
    removeLine: () => "line",
  };
  const newChat = vi.fn();
  render(
    <AllChats
      chats={chats}
      words={words}
      port={port}
      newChat={newChat}
      row={(one, { children }) => (
        <button data-chat={one.id}>{children}</button>
      )}
    />,
  );
  return { port, newChat };
}

const rows = () =>
  [...document.querySelectorAll("[data-chat]")].map((row) =>
    row.getAttribute("data-chat"),
  );
const button = (name: string) => screen.getByRole("button", { name });
const press = (name: string) =>
  fireEvent.pointerDown(button(name), { button: 0, pointerType: "mouse" });
const search = (value: string) =>
  fireEvent.change(screen.getByRole("searchbox"), { target: { value } });

describe("all chats of a bot", () => {
  const chats = [
    chat("Ledger", 1),
    chat("Trip", 3),
    chat("Old", 2, { archived: true }),
  ];

  test("lists the latest first, without the archived", () => {
    all(chats);
    expect(rows()).toEqual(["Trip", "Ledger"]);
  });

  test("finds by name, and says where nothing matches", () => {
    all(chats);
    search("  ledg ");
    expect(rows()).toEqual(["Ledger"]);
    search("none");
    expect(screen.getByRole("note").textContent).toBe("noMatch");
  });

  test("shows the archived while asked for, and brings one back", () => {
    const { port } = all(chats);
    fireEvent.click(button("archived"));
    expect(rows()).toEqual(["Old"]);
    press("more Old");
    fireEvent.click(screen.getByRole("menuitem", { name: "unarchive" }));
    expect(port.archive).toHaveBeenCalledWith(
      expect.objectContaining({ id: "Old" }),
      false,
    );
  });

  test("says there is nothing archived", () => {
    all([chat("a", 1)]);
    fireEvent.click(button("archived"));
    expect(screen.getByRole("note").textContent).toBe("noArchived");
  });

  test("deletes only after asking", async () => {
    const { port, newChat } = all(chats);
    fireEvent.click(button("newChat"));
    expect(newChat).toHaveBeenCalledTimes(1);
    press("more Trip");
    fireEvent.click(screen.getByRole("menuitem", { name: "remove" }));
    expect(port.remove).not.toHaveBeenCalled();
    fireEvent.click(button("remove"));
    await waitFor(() => expect(port.remove).toHaveBeenCalledTimes(1));
  });
});
