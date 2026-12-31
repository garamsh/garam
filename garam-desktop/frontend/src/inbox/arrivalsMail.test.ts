import { describe, expect, it, vi } from "vitest";

import type { Mail } from "../core/hub";
import { type ArrivalsMail, mailPort } from "./arrivalsMail";

const one = (id: string, sender: string, recipient: string, read = true) =>
  ({
    id,
    sender,
    recipient,
    body: id,
    sentAt: "2026-12-28T14:00:00Z",
    read,
  }) as unknown as Mail;

describe("mailPort", () => {
  it("tells one counterpart's exchange and reads what came in it", async () => {
    const markRead = vi.fn(async () => {});
    const port = mailPort({
      exchanged: async () => [
        one("asked", "owner", "kai"),
        one("other", "roa", "owner", false),
        one("answered", "kai", "owner", false),
      ],
      markRead,
      send: vi.fn(),
      me: "owner",
      reached: async () => [],
      who: (id) => ({ id, name: id, bot: id !== "owner" }),
      standing: () => ({}),
      organizations: () => [],
    } satisfies ArrivalsMail);
    const messages = await port.thread!({ from: { id: "kai" } } as never);
    expect(messages.map((each) => each.id)).toEqual(["asked", "answered"]);
    expect(markRead).toHaveBeenCalledExactlyOnceWith("answered");
  });
});
