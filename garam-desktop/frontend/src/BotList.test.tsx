import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotList } from "./BotList";
import { LanguageProvider } from "./i18n";
import type { Bot } from "./place";
import { stubCore } from "./stubCore";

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
