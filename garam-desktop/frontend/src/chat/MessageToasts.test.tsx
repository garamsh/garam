// @vitest-environment jsdom
import { Toaster } from "@garam/design/ui/toast";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { MessageToasts } from "./MessageToasts";
import { showingChat } from "./shownChat";
import type { UnreadChats } from "../inbox/waiting";

afterEach(() => {
  cleanup();
  showingChat(undefined);
  vi.useRealTimers();
});

const chat = (bot: string, message: string) => ({
  bot,
  name: bot,
  message,
  body: `said ${message}`,
  unread: 1,
  fromBot: true,
  source: "",
});

const answered = (...chats: ReturnType<typeof chat>[]): UnreadChats => ({
  chats,
  sources: [""],
});

const kinds = (chats: boolean) => async () => ({ chats, faults: true });

function mount(notifications = kinds(true)) {
  const open = vi.fn();
  const core = { notifications };
  const view = (read: UnreadChats | undefined) => (
    <Toaster label="Notices" closeLabel="Close">
      <MessageToasts core={core} read={read} open={open} />
    </Toaster>
  );
  const { rerender, unmount } = render(view(undefined));
  const read = async (next: UnreadChats | undefined) => {
    await act(async () => rerender(view(next)));
  };
  return { read, open, unmount };
}

test("says what an organization's bot's task failed for in the reader's words", async () => {
  const { read } = mount();
  await read(answered(chat("mira", "1")));

  await read({
    chats: [
      { ...chat("mira", "2"), failed: "balanceEmpty" },
      { ...chat("noa", "3"), failed: "laterReason" },
    ],
    sources: [""],
  });

  expect(
    screen.getByText(/the API credit it runs on is used up/),
  ).toBeDefined();
  expect(screen.queryByText("said 2")).toBeNull();
  expect(screen.getByText("said 3")).toBeDefined();
});

test("tells what is written after the first look, one toast a bot", async () => {
  const { read, open } = mount();
  await read(answered(chat("mira", "1")));
  expect(screen.queryByText("said 1")).toBeNull();

  await read(answered(chat("mira", "2")));
  expect(screen.getByText("said 2")).toBeDefined();
  await read(answered(chat("mira", "3")));
  expect(screen.getAllByRole("status")).toHaveLength(1);
  fireEvent.click(screen.getByText("said 3"));

  expect(open).toHaveBeenCalledWith("mira", undefined);
  expect(screen.queryByText("said 3")).toBeNull();
});

test("does not take as news what a place first holds", async () => {
  const { read } = mount();
  await read(answered());
  const there = { ...chat("kit", "1"), source: "acme" };
  await read({ chats: [there], sources: ["", "acme"] });
  expect(screen.queryByText("said 1")).toBeNull();

  await read({ chats: [{ ...there, message: "2" }], sources: ["", "acme"] });
  expect(screen.getByRole("status").textContent).toContain("kit");
});

test("takes a toast away once its chat is read", async () => {
  const { read } = mount();
  await read(answered());
  await read(answered(chat("mira", "1")));
  await read(answered());

  expect(screen.queryByRole("status")).toBeNull();
});

test("tells nothing of the chat on the screen", async () => {
  const { read } = mount();
  await read(answered());
  act(() => showingChat("mira"));
  await read(answered(chat("mira", "1"), chat("kit", "2")));

  expect(screen.queryByText("said 1")).toBeNull();
  expect(screen.getByText("said 2")).toBeDefined();
  act(() => showingChat("kit"));
  expect(screen.queryByRole("status")).toBeNull();
});

test("tells nothing where chats are turned off", async () => {
  const { read } = mount(kinds(false));
  await read(answered());
  await read(answered(chat("mira", "1")));

  expect(screen.queryByRole("status")).toBeNull();
});

test("tells nothing once it is gone", async () => {
  let answer: (kinds: { chats: boolean; faults: boolean }) => void;
  const asked = vi.fn(
    () =>
      new Promise<{ chats: boolean; faults: boolean }>((resolve) => {
        answer = resolve;
      }),
  );
  const { read, unmount } = mount(asked);
  await read(answered());
  await read(answered(chat("mira", "1")));
  unmount();
  await act(async () => answer({ chats: true, faults: true }));

  expect(screen.queryByRole("status")).toBeNull();
});

test("loses nothing to a read that lands before the choice", async () => {
  const answers: ((kinds: { chats: boolean; faults: boolean }) => void)[] = [];
  const { read } = mount(() => new Promise((resolve) => answers.push(resolve)));
  await read(answered());
  await read(answered(chat("mira", "1")));
  await read(answered(chat("mira", "1")));
  await act(async () => {
    for (const answer of answers) answer({ chats: true, faults: true });
  });

  expect(screen.getByText("said 1")).toBeDefined();
});

test("goes by the last choice read, and tells nothing before one", async () => {
  const notifications = vi
    .fn()
    .mockRejectedValueOnce(new Error("no"))
    .mockResolvedValueOnce({ chats: true, faults: true })
    .mockRejectedValue(new Error("no"));
  const { read } = mount(notifications);
  await read(answered());
  await read(answered(chat("mira", "1")));
  expect(screen.queryByRole("status")).toBeNull();

  await read(answered(chat("mira", "1")));
  expect(screen.getByText("said 1")).toBeDefined();
  await read(answered(chat("mira", "1"), chat("kit", "2")));
  expect(screen.getByText("said 2")).toBeDefined();
});

test("tells each chat of a bot by itself, and opens the one pressed", async () => {
  const { read, open } = mount();
  const first = { ...chat("mira", "1"), chat: "mira" };
  const second = { ...chat("mira", "2"), chat: "mira~2" };
  await read(answered());
  act(() => showingChat("mira"));

  await read(answered(first, second));

  expect(screen.queryByText("said 1")).toBeNull();
  fireEvent.click(screen.getByText("said 2"));
  expect(open).toHaveBeenCalledWith("mira", "mira~2");
});
