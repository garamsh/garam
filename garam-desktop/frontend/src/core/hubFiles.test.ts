import { beforeEach, describe, expect, it, vi } from "vitest";

const service = vi.hoisted(() => ({
  SendMessageWithFiles: vi.fn(),
  MessageFile: vi.fn(),
  ChatBots: vi.fn(),
}));

vi.mock(
  "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app/messageservice",
  () => service,
);

const accounts = vi.hoisted(() => ({ Availability: vi.fn() }));

vi.mock(
  "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app/accountservice",
  () => accounts,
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
      "",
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

describe("hubCore cluster bots", () => {
  it("lists an organization's cluster bots, none for a null answer", async () => {
    const bot = {
      grn: "grn:acme/iam/bot/decl-helper",
      org: "acme",
      name: "helper",
      namespace: "org-acme",
      instance: "grn:acme/iam/instance/default",
      instanceName: "default",
    };
    service.ChatBots.mockResolvedValueOnce([bot]).mockResolvedValueOnce(null);
    expect(await hubCore.chatBots("acme")).toEqual([bot]);
    expect(service.ChatBots).toHaveBeenCalledWith("acme");
    expect(await hubCore.chatBots("acme")).toEqual([]);
  });

  it("asks garam whether a cluster bot can take a message, by its declaration and place", async () => {
    const answer = { status: "True", reason: "Ready" };
    accounts.Availability.mockResolvedValueOnce(answer);
    expect(
      await hubCore.chatBotAvailability({
        grn: "grn:acme/iam/bot/decl-helper",
        org: "acme",
        name: "helper",
        namespace: "org-acme",
        instance: "grn:acme/iam/instance/9f",
        instanceName: "lab-1",
      }),
    ).toBe(answer);
    expect(accounts.Availability).toHaveBeenCalledWith(
      {
        id: "decl-helper",
        name: "helper",
        namespace: "org-acme",
        place: {
          grn: "grn:acme/iam/instance/9f",
          name: "lab-1",
          org: "acme",
          installation: "",
          instance: "9f",
        },
      },
      null,
    );
  });
});
