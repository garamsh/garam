import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { stubCore } from "../testing/stubCore";
import { BotSettings } from "./BotSettings";

afterEach(cleanup);

const settings = (workersOn?: boolean) =>
  render(
    <BotSettings
      core={stubCore()}
      bot={{ name: "loa" } as Parameters<typeof BotSettings>[0]["bot"]}
      called="Loa"
      now={0}
      changed={() => {}}
      restart={() => {}}
      remove={() => {}}
      workersOn={workersOn}
    />,
  );

test("the secrets for workers show only where workers are on", () => {
  settings();
  expect(screen.queryByRole("button", { name: "Secrets" })).toBeNull();
  cleanup();

  settings(true);
  screen.getByRole("button", { name: "Secrets" });
});

test("work left by workers has a section only where there is some", () => {
  const remove = async () => {};
  const look = async () => ({ bytes: 1, unknown: false, checked: "c" });
  const title = { name: "Work left from deleted chats" };
  const with_ = (items: { id: string; worker: string; bytes: number }[]) =>
    render(
      <BotSettings
        core={stubCore()}
        bot={{ name: "loa" } as Parameters<typeof BotSettings>[0]["bot"]}
        called="Loa"
        now={0}
        changed={() => {}}
        restart={() => {}}
        remove={() => {}}
        workersOn
        leftWork={{ items, look, remove }}
      />,
    );

  with_([]);
  expect(screen.queryByRole("button", title)).toBeNull();
  cleanup();

  with_([{ id: "a", worker: "Photos", bytes: 1 }]);
  screen.getByRole("button", title);
});
