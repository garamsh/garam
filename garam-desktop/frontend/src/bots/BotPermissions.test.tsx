import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { Action } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/orgpolicy";
import { BotPermissions } from "./BotPermissions";
import { Kind } from "../core/hub";
import type { BotPermissions as Read } from "../core/hub";
import { LanguageProvider } from "../i18n";
import type { Bot, BotSettings } from "../core/place";
import { Fault } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { botSettings } from "../testing/stubSettings";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const bot: Bot = {
  name: "ada",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  role: "",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  activity: { finished: [] },
  available: { status: "True", reason: "Available", since: "" },
  fault: Fault.NoFault,
};

const person = (id: string, name: string, kind = Kind.KindBot) => ({
  id,
  kind,
  name,
  role: "",
  soul: "",
  look: "",
});

const read = (over: Partial<Read> = {}): Read =>
  ({
    senders: [],
    others: [],
    limits: { mailsPerHour: 30, wakeDepth: 8, wakes: 32 },
    ...over,
  }) as Read;

test("says whom a sender may reach by name, and by ID where it was not read", async () => {
  const core = { ...stubCore(), botPermissions: async () => read() };
  const shown = (called?: string) => (
    <BotPermissions core={core} bot={bot} called={called} changed={vi.fn()} />
  );
  const { rerender } = render(shown("Ada Lovelace"));
  await screen.findByRole("heading", { name: "Allowed to reach Ada Lovelace" });
  rerender(shown());
  await screen.findByRole("heading", { name: "Allowed to reach ada" });
});

test("allows a sender and takes a standing allow back", async () => {
  const allowSender = vi.fn(async () => {});
  const takeBackSender = vi.fn(async () => {});
  const core = {
    ...stubCore(),
    botPermissions: async () =>
      read({
        senders: [
          {
            id: "bob",
            name: "Bob",
            kind: Kind.KindBot,
            actions: [],
            mailOnly: false,
          },
        ],
        others: [person("cal", "Cal")] as never,
      }),
    allowSender,
    takeBackSender,
  };
  render(<BotPermissions core={core} bot={bot} changed={vi.fn()} />);

  fireEvent.click(await screen.findByRole("button", { name: "Take back Bob" }));
  await waitFor(() =>
    expect(takeBackSender).toHaveBeenCalledWith("ada", "bob"),
  );

  fireEvent.change(await screen.findByLabelText("Who to allow"), {
    target: { value: "cal" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Allow" }));
  await waitFor(() => expect(allowSender).toHaveBeenCalledWith("ada", "cal"));
});

test("says a bot is allowed messages only, under the PC-wide limits", async () => {
  const core = {
    ...stubCore(),
    botPermissions: async () =>
      read({
        senders: [
          {
            id: "bob",
            name: "Bob",
            kind: Kind.KindBot,
            actions: [],
            mailOnly: true,
          },
        ],
        limits: { mailsPerHour: 7, wakeDepth: 2, wakes: 3 },
      }),
  };
  render(<BotPermissions core={core} bot={bot} changed={vi.fn()} />);

  expect(
    await screen.findByText(/A bot never chats with or wakes another bot/),
  ).toBeTruthy();
  expect(
    screen.getByText(/7 messages an hour, wake chains 2 deep, 3 wakes/),
  ).toBeTruthy();
});

test("adds and removes a site through the declaration", async () => {
  let kept = botSettings();
  const updateBot = vi.fn(async (_: string, form: BotSettings["settings"]) => {
    kept = { ...kept, settings: form };
    return { afterCurrentUnsupported: false };
  });
  const changed = vi.fn();
  const core = { ...stubCore(), updateBot, readBot: async () => kept };
  render(<BotPermissions core={core} bot={bot} changed={changed} />);

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Remove api.anthropic.com",
    }),
  );
  await waitFor(() => expect(updateBot).toHaveBeenCalledTimes(1));
  expect(updateBot.mock.calls[0]).toMatchObject([
    "ada",
    { environment: { internet: [] } },
  ]);

  fireEvent.change(screen.getByLabelText("Site"), {
    target: { value: "not a host" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add site" }));
  expect(await screen.findByRole("alert")).toBeTruthy();
  expect(updateBot).toHaveBeenCalledTimes(1);

  fireEvent.change(screen.getByLabelText("Site"), {
    target: { value: "Example.com" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add site" }));
  await waitFor(() => expect(updateBot).toHaveBeenCalledTimes(2));
  expect(updateBot.mock.calls[1]).toMatchObject([
    "ada",
    { environment: { internet: ["example.com"] } },
  ]);
  expect(changed).toHaveBeenCalled();
});

test("a Bot the app may not write shows its sites without a way to change them", async () => {
  const core = {
    ...stubCore(),
    readBot: async () => botSettings("claude-code", { owner: "operator" }),
  };
  render(<BotPermissions core={core} bot={bot} changed={vi.fn()} />);

  expect(await screen.findByText("api.anthropic.com")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Add site" })).toBeNull();
});

test("speaks Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  const core = {
    ...stubCore(),
    botPermissions: async () =>
      read({
        senders: [
          {
            id: "bob",
            name: "Bob",
            kind: Kind.KindBot,
            actions: [],
            mailOnly: true,
          },
        ],
      }),
  };
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <BotPermissions core={core} bot={bot} changed={vi.fn()} />
    </LanguageProvider>,
  );

  expect(await screen.findByText("ada에게 닿을 수 있는 대상")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Bob 회수" })).toBeTruthy();
  expect(screen.getByText(/다른 봇과 채팅하거나 깨우지 않습니다/)).toBeTruthy();
  expect(screen.getByText("닿을 수 있는 사이트")).toBeTruthy();
  expect(screen.getByRole("button", { name: "사이트 추가" })).toBeTruthy();
});

test("a site edit keeps what another tab changed since this one opened", async () => {
  const updateBot = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  let current = botSettings();
  const core = { ...stubCore(), updateBot, readBot: async () => current };
  render(<BotPermissions core={core} bot={bot} changed={vi.fn()} />);
  await screen.findByText("api.anthropic.com");

  current = botSettings("claude-code", {
    settings: {
      ...botSettings().settings,
      definition: {
        ...botSettings().settings.definition,
        soul: "Changed elsewhere.",
      },
    },
  });
  fireEvent.change(screen.getByLabelText("Site"), {
    target: { value: "example.com" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add site" }));

  await waitFor(() => expect(updateBot).toHaveBeenCalledTimes(1));
  expect(updateBot.mock.calls[0]).toMatchObject([
    "ada",
    {
      definition: { soul: "Changed elsewhere." },
      environment: { internet: ["api.anthropic.com", "example.com"] },
    },
  ]);
});

test("a site already declared is not written again", async () => {
  const updateBot = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const core = { ...stubCore(), updateBot };
  render(<BotPermissions core={core} bot={bot} changed={vi.fn()} />);
  await screen.findByText("api.anthropic.com");

  fireEvent.change(screen.getByLabelText("Site"), {
    target: { value: "api.anthropic.com" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add site" }));

  await waitFor(() =>
    expect(screen.getByLabelText("Site")).toHaveProperty("value", ""),
  );
  expect(updateBot).not.toHaveBeenCalled();
});

test("a failed read of the allows does not hide a failed write", async () => {
  const core = {
    ...stubCore(),
    botPermissions: async () => {
      throw new Error("no hub");
    },
    updateBot: async () => {
      throw new Error("refused");
    },
  };
  render(<BotPermissions core={core} bot={bot} changed={vi.fn()} />);
  await screen.findByText(/Couldn’t read the permissions/);

  fireEvent.change(screen.getByLabelText("Site"), {
    target: { value: "example.com" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Add site" }));

  expect(await screen.findByText(/Couldn’t change it/)).toBeTruthy();
  expect(screen.getByText(/Couldn’t read the permissions/)).toBeTruthy();
});

test("shows what an organization denies of the bot, with when it was fetched", async () => {
  const fetchedAt = "2026-12-12T09:00:00Z";
  const core = {
    ...stubCore(),
    botPermissions: async () => read(),
    readBot: async () => botSettings("claude-code", {}),
    organizationDecisions: async () => ({
      labels: { notes: "Notes" },
      organizations: [
        {
          id: "acme",
          fetchedAt,
          offline: true,
          unknown: false,
          decisions: [
            {
              action: Action.ToolCall,
              target: "notes",
              known: true,
              allow: false,
              reason: "the organization acme denies this",
            },
            {
              action: Action.SiteReach,
              target: "ok.example",
              known: true,
              allow: true,
              reason: "",
            },
            {
              action: Action.SecretUse,
              target: "key",
              known: false,
              allow: false,
              reason:
                "no current decision of the organization acme is held and garam.sh cannot be reached",
            },
          ],
        },
      ],
    }),
  };
  render(
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      <BotPermissions core={core} bot={bot} changed={() => {}} />
    </LanguageProvider>,
  );

  await screen.findByText("Decided by acme");
  expect(screen.getByText(/garam\.sh can’t be reached/)).toBeTruthy();
  expect(screen.getByText("Notes")).toBeTruthy();
  expect(screen.getByText("the organization acme denies this")).toBeTruthy();
  expect(
    screen.getByText(/no current decision of the organization acme/),
  ).toBeTruthy();
  expect(screen.queryByText("ok.example")).toBeNull();
});

test("says an organization does not know the bot and denies all it could decide", async () => {
  const core = {
    ...stubCore(),
    botPermissions: async () => read(),
    readBot: async () => botSettings("claude-code", {}),
    organizationDecisions: async () => ({
      labels: {},
      organizations: [
        {
          id: "acme",
          fetchedAt: null,
          offline: false,
          unknown: true,
          decisions: [
            {
              action: Action.SiteReach,
              target: "x.example",
              known: false,
              allow: false,
              reason: "the organization acme does not know this bot",
            },
          ],
        },
      ],
    }),
  };
  render(
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      <BotPermissions core={core} bot={bot} changed={() => {}} />
    </LanguageProvider>,
  );

  await screen.findByText(/acme doesn’t know this bot/);
  expect(screen.getByText("x.example")).toBeTruthy();
  expect(
    screen.getByText("the organization acme does not know this bot"),
  ).toBeTruthy();
});
