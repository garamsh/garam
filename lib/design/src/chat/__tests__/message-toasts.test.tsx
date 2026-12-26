// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import {
  MessageToasts,
  type BotMessage,
  type UnreadMessages,
} from "../message-toasts";

afterEach(cleanup);

function said(bot: string, message: string, body: string): BotMessage {
  return {
    bot,
    name: bot,
    message,
    body,
    fromBot: true,
    source: "here",
  };
}

const unread = (...chats: BotMessage[]): UnreadMessages => ({
  chats,
  sources: ["here"],
});

function toasts(wants = true) {
  const wanted = vi.fn(() => Promise.resolve(wants));
  const element = (read: UnreadMessages, shown?: string) => (
    <MessageToasts
      read={read}
      wanted={wanted}
      shown={shown}
      face={() => null}
      open={() => {}}
    />
  );
  const view = render(element(unread(said("Ada", "1", "before"))));
  // The next read, once the choice it asks for has answered.
  const read = async (next: UnreadMessages, shown?: string) => {
    view.rerender(element(next, shown));
    await act(async () => {});
  };
  return { wanted, read };
}

describe("a bot's message notice", () => {
  test("does not tell what was unread at the first read", async () => {
    const { read } = toasts();

    await read(unread(said("Ada", "1", "before")));
    expect(screen.queryByText("before")).toBeNull();

    await read(unread(said("Ada", "2", "after")));
    expect(screen.getByText("after")).toBeDefined();
  });

  test("does not tell of the chat on the screen", async () => {
    const { read } = toasts();

    await read(
      unread(said("Ada", "2", "seen"), said("Bo", "3", "unseen")),
      "Ada",
    );

    expect(screen.queryByText("seen")).toBeNull();
    expect(screen.getByText("unseen")).toBeDefined();
  });

  test("tells nothing to a person who turned it off", async () => {
    const { read, wanted } = toasts(false);

    await read(unread(said("Ada", "2", "after")));

    expect(wanted).toHaveBeenCalled();
    expect(screen.queryByText("after")).toBeNull();
  });
});
