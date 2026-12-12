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

  it("sends the files with the chat", async () => {
    const files = [{ name: "a.csv", type: "text/csv", data: "YSxi" }];
    await hubCore.sendWithFiles("mira", "look", files);
    expect(service.SendMessageWithFiles).toHaveBeenCalledWith(
      "mira",
      "look",
      files,
    );
  });

  it("reads a file of a message", async () => {
    const file = { name: "a.csv", type: "text/csv", data: "YSxi" };
    service.MessageFile.mockResolvedValue(file);
    expect(await hubCore.messageFile("m1", 0)).toBe(file);
    expect(service.MessageFile).toHaveBeenCalledWith("m1", 0);
  });
});
