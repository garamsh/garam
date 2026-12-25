// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { quoteOf } from "../quote";
import { type ChatLine, ChatTranscript } from "../transcript";

afterEach(cleanup);

const line = (over: Partial<ChatLine>): ChatLine => ({
  id: "m1",
  mine: false,
  name: "Scout",
  sentAt: "2026-12-01T09:00:00Z",
  time: "9:00",
  dayKey: "2026-12-01",
  day: "Dec 1",
  body: "hello",
  ...over,
});

describe("a chat's messages", () => {
  test("names a day once, over its first message", () => {
    render(
      <ChatTranscript
        label="Messages"
        lines={[
          line({}),
          line({ id: "m2" }),
          line({ id: "m3", dayKey: "2026-12-02", day: "Dec 2" }),
        ]}
      />,
    );
    expect(screen.getAllByText("Dec 1")).toHaveLength(1);
    expect(screen.getAllByText("Dec 2")).toHaveLength(1);
  });

  test("names another over their message, and not the reader", () => {
    render(
      <ChatTranscript
        label="Messages"
        lines={[line({}), line({ id: "m2", mine: true, name: "Ann" })]}
      />,
    );
    expect(screen.getByText("Scout")).toBeTruthy();
    expect(screen.queryByText("Ann")).toBeNull();
  });
});

describe("a chat's days and faces", () => {
  test("names no day where every message is of today", () => {
    render(
      <ChatTranscript
        label="Messages"
        lines={[line({ today: true, day: "Today" })]}
      />,
    );
    expect(screen.queryByText("Today")).toBeNull();
  });

  test("names each day once where one is of an earlier day", () => {
    render(
      <ChatTranscript
        label="Messages"
        lines={[
          line({}),
          line({ id: "m2", dayKey: "today", day: "Today", today: true }),
        ]}
      />,
    );
    expect(screen.getByText("Dec 1")).toBeTruthy();
    expect(screen.getByText("Today")).toBeTruthy();
  });

  test("draws no face and no name in a chat of two", () => {
    render(
      <ChatTranscript
        direct
        label="Messages"
        lines={[line({ face: <img alt="face" />, said: "Scout said" })]}
      />,
    );
    expect(screen.queryByText("Scout")).toBeNull();
    expect(screen.queryByAltText("face")).toBeNull();
    expect(screen.getByText("Scout said")).toBeTruthy();
    expect(screen.getByText("9:00")).toBeTruthy();
  });
});

describe("the line under a message", () => {
  test("copies what was written", async () => {
    const write = vi.fn(async () => {});
    render(
      <ChatTranscript
        label="Messages"
        copy={{ label: "Copy", write }}
        lines={[line({ text: "**hello**" })]}
      />,
    );
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    });
    expect(write).toHaveBeenCalledWith("**hello**");
  });

  test("has no copy button for a message with no words given", () => {
    render(
      <ChatTranscript
        label="Messages"
        copy={{ label: "Copy", write: async () => {} }}
        lines={[line({})]}
      />,
    );
    expect(screen.queryByRole("button", { name: "Copy" })).toBeNull();
  });
});

describe("a reply's quote", () => {
  test("is drawn in the message, and a message's reply button names it", () => {
    const start = vi.fn();
    render(
      <ChatTranscript
        lines={[
          line({
            mine: true,
            text: "why?",
            quote: { author: "Scout", text: "sales rose" },
          }),
        ]}
        reply={{ label: "Reply", start }}
      />,
    );
    expect(screen.getByText("sales rose")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Reply" }));
    expect(start).toHaveBeenCalledWith("m1");
  });

  test("is the message replied to, followed through one said again", () => {
    const first = { sender: "me", body: "report" };
    const asked = { sender: "me", body: "why?", repliedTo: "1" };
    const find = (id: string) =>
      id === "1" ? first : id === "2" ? asked : undefined;
    const mine = (body: string, repliedTo?: string) => ({
      sender: "me",
      body,
      repliedTo,
    });

    expect(quoteOf(mine("why?"), find)).toBeUndefined();
    expect(quoteOf(mine("why?", "1"), find)).toBe(first);
    expect(quoteOf(mine("report", "1"), find)).toBeUndefined();
    expect(quoteOf(mine("why?", "2"), find)).toBe(first);
    expect(quoteOf(mine("why?", "0"), find)).toBe("unknown");
    const older = { sender: "bot", body: "sales", again: false };
    expect(quoteOf({ ...mine("why?", "0"), quoted: older }, find)).toBe(older);
    const said = { sender: "bot", body: "sales rose" };
    const again = { sender: "me", body: "x", again: true };
    expect(quoteOf({ ...mine("x", "0"), quoted: again }, find)).toBeUndefined();
    expect(
      quoteOf({ ...mine("x", "0"), quoted: { ...again, quoted: said } }, find),
    ).toBe(said);
  });
});
