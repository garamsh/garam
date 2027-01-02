import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { stubCore } from "../testing/stubCore";
import { BotSettings } from "./BotSettings";
import type { LeftWorkPort } from "./LeftWork";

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
  const look = async () => ({
    bytes: 1,
    unknown: false,
    unsaved: 0,
    checked: "c",
  });
  const title = { name: "Work left from deleted chats" };
  const with_ = (items: LeftWorkPort["items"]) =>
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
        leftWork={{ items, look, remove, open: remove }}
      />,
    );

  with_([]);
  expect(screen.queryByRole("button", title)).toBeNull();
  cleanup();

  with_([
    { id: "a", worker: "Photos", since: "2027-01-02T00:00:00Z", unread: false },
  ]);
  screen.getByRole("button", title);
});
