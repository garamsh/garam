// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";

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
