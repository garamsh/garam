import { describe, expect, it } from "vitest";

import { boxPort } from "./boxPort";

const mail = (
  id: string,
  sender: string,
  recipient: string,
  body: string,
  read: boolean,
) => ({
  id,
  sender,
  recipient,
  body,
  read,
  sentAt: `2027-01-01T0${id}:00:00Z`,
});

describe("boxPort", () => {
  it("tells the bot's mail by whom it was exchanged with", async () => {
    const port = boxPort(
      {
        participants: async () =>
          [{ id: "kim", name: "Kim", kind: "bot" }] as never,
        exchanged: async () =>
          [
            mail("1", "owner", "rex", "back up\nthe photos", true),
            mail("2", "rex", "owner", "done", false),
            mail("3", "kim", "rex", "a photo", false),
          ] as never,
      },
      "rex",
      "Me",
    );

    const threads = await port.read();

    expect(
      threads.map((one) => [one.with.name, one.title, one.unread]),
    ).toEqual([
      // What the bot wrote and was not read is not the bot's to read.
      ["Me", "done", false],
      ["Kim", "a photo", true],
    ]);
    expect(threads[0]!.messages.map((one) => one.text)).toEqual([
      "back up\nthe photos",
      "done",
    ]);
  });
});
