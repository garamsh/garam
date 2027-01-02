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
