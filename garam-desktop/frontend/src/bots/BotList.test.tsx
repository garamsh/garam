import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotList } from "./BotList";
import { giveParts } from "./madeParts";
import { LanguageProvider } from "../i18n";
import type { HubWork } from "../core/hub";
import type { Bot } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const bot = (name: string, over: Partial<Bot>): Bot =>
  ({
    name,
    stopped: false,
    stopping: false,
    activity: {},
    available: {
      status: "False",
      reason: "Stopped",
      since: "2026-12-05T14:02:00",
    },
    ...over,
  }) as unknown as Bot;

test("names each bot's state in Korean where the account speaks it", async () => {
  const language = {
    language: vi.fn(async () => "ko"),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={language as never}>
      <BotList
        core={stubCore()}
        bots={[
          bot("mira", { stopped: true }),
          bot("noor", { available: undefined }),
        ]}
        open={() => {}}
        newBot={() => {}}
        changed={() => {}}
        paused={() => {}}
        chat={() => {}}
      />
    </LanguageProvider>,
  );

  expect(
    (await screen.findByRole("row", { name: /mira/ })).textContent,
  ).toContain("일시 중지됨");
  expect(screen.getByRole("row", { name: /noor/ }).textContent).toContain(
    "알 수 없음",
  );
});

test("marks the bot whose registration ended as disconnected from the organization, whoever ended it, and says what stays", async () => {
  const drawn = (selected?: string) => (
    <BotList
      core={{
        ...stubCore(),
        registrations: async () =>
          [{ bot: "scout", state: RegistrationState.StateEnded }] as never,
      }}
      bots={[bot("scout", { stopped: true }), bot("mira", { stopped: true })]}
      selected={selected}
      open={() => {}}
      newBot={() => {}}
      changed={() => {}}
      paused={() => {}}
      chat={() => {}}
    />
  );
  const { rerender } = render(drawn());

  const row = await screen.findByRole("row", {
    name: /scout.*Disconnected from the organization/,
  });
  expect(row.textContent).toContain("Disconnected from the organization");
  expect(screen.getByRole("row", { name: /mira/ }).textContent).not.toContain(
    "Disconnected from the organization",
  );
  rerender(drawn("scout"));
  expect(
    screen.getByText(/Its memory, files and your chats stay on this PC/),
  ).toBeTruthy();
});

test("says on the opened bot's own page what it was not given", async () => {
  await giveParts("made", [
    { name: "HubSpot", give: () => Promise.reject(new Error("no")) },
  ]);
  render(
    <BotList
      core={stubCore()}
      bots={[bot("made", {})]}
      selected="made"
      open={() => {}}
      newBot={() => {}}
      changed={() => {}}
      paused={() => {}}
      chat={() => {}}
    />,
  );

  expect(
    await screen.findByText("The bot is created, but it did not get HubSpot."),
  ).toBeTruthy();
  await giveParts("made", []);
});

test("offers a seat of the chosen organization on the opened bot's own page, and none without one", async () => {
  const drawn = (org?: { id: string; name: string }) => (
    <BotList
      core={{ ...stubCore(), registrations: async () => [] }}
      org={org}
      bots={[bot("mira", {})]}
      selected="mira"
      open={() => {}}
      newBot={() => {}}
      changed={() => {}}
      paused={() => {}}
      chat={() => {}}
    />
  );
  const { rerender } = render(drawn({ id: "o1", name: "Acme" }));
  expect(await screen.findByRole("button", { name: /Acme/ })).toBeTruthy();

  rerender(drawn());
  expect(screen.queryByRole("button", { name: /Acme/ })).toBeNull();
});

// The table calls a work its bot did not name as the chat does (ADR-0513).
test("calls the work in hand by what was asked where its bot gave no name", async () => {
  const at = new Date().toISOString();
  render(
    <BotList
      core={{
        ...stubCore(),
        works: async () => [
          {
            message: "1",
            bot: "mira",
            name: "",
            asked: "Run the **payment** tests\nand tell me",
            state: "running" as HubWork["state"],
            startedAt: at,
            steps: 1,
          },
        ],
      }}
      bots={[
        bot("mira", {
          activity: {
            current: { summary: "Writing", startedAt: at },
            finished: [],
          },
          available: { status: "True", reason: "Ready", since: at },
        }),
      ]}
      open={() => {}}
      newBot={() => {}}
      changed={() => {}}
      paused={() => {}}
      chat={() => {}}
    />,
  );

  const row = await screen.findByRole("row", { name: /mira/ });
  await waitFor(() =>
    expect(row.textContent).toContain("Run the payment tests"),
  );
  expect(row.textContent).not.toContain("and tell me");
});

test("a bot that works in a further chat of its stands as working", async () => {
  const ready = bot("mira", {
    available: { status: "True", reason: "", since: "2026-12-05T14:02:00" },
  } as never);
  render(
    <BotList
      core={stubCore()}
      bots={[ready]}
      chatBots={{
        c2: {
          of: "mira",
          state: bot("chat-1", { activity: { current: { id: "t" } } } as never),
        },
      }}
      open={() => {}}
      newBot={() => {}}
      changed={() => {}}
      paused={() => {}}
      chat={() => {}}
    />,
  );

  expect(
    (await screen.findByRole("row", { name: /mira/ })).textContent,
  ).toContain("Working");
});
