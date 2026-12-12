import { beforeEach, describe, expect, it, vi } from "vitest";

const service = vi.hoisted(() => ({
  SendMessageWithFiles: vi.fn(),
  MessageFile: vi.fn(),
}));

vi.mock(
  "../bindings/github.com/garamsh/garam/garam-desktop/internal/app/messageservice",
  () => service,
);

import { hubCore } from "./hub";

describe("hubCore attachments", () => {
  beforeEach(() => {
    service.SendMessageWithFiles.mockReset().mockResolvedValue({});
    service.MessageFile.mockReset();
  });

  it("sends the files with the chat in the default conversation", async () => {
    const files = [{ name: "a.csv", type: "text/csv", data: "YSxi" }];
    await hubCore.sendWithFiles("mira", "look", files);
    expect(service.SendMessageWithFiles).toHaveBeenCalledWith(
      "mira",
      "default",
      "look",
      files,
    );
  });

  it("sends the files into a topic", async () => {
    await hubCore.sendWithFiles("mira", "look", [], "topic-1");
    expect(service.SendMessageWithFiles).toHaveBeenCalledWith(
      "mira",
      "topic-1",
      "look",
      [],
    );
  });

  it("reads a file of a message", async () => {
    const file = { name: "a.csv", type: "text/csv", data: "YSxi" };
    service.MessageFile.mockResolvedValue(file);
    expect(await hubCore.messageFile("m1", 0)).toBe(file);
    expect(service.MessageFile).toHaveBeenCalledWith("m1", 0);
  });
});
