import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotUsage } from "./BotUsage";
import type { BotUsage as Usage } from "./organization";

afterEach(cleanup);

const usage = (over: Partial<Usage>): Usage => ({
  period: "2026-12-01",
  notices: [],
  ...over,
});

const show = (answer: () => Promise<Usage>) =>
  render(<BotUsage core={{ botUsage: answer }} org="acme" />);

test("says no bot was stopped, with no hours, limit or bar", async () => {
  show(async () => usage({}));

  expect(
    await screen.findByText("No bot’s workspace was stopped this month."),
  ).toBeDefined();
  expect(screen.queryByRole("progressbar")).toBeNull();
  expect(screen.queryByText(/hours|limit/i)).toBeNull();
  expect(screen.queryByRole("list", { name: "Notices" })).toBeNull();
});

test("names the bot of each stop of a workspace for its egress", async () => {
  show(async () =>
    usage({
      notices: [
        { kind: "egress-limit", at: "2026-12-09T10:00:00Z", bot: "rev" },
        { kind: "egress-limit", at: "2026-12-10T10:00:00Z", bot: "mira" },
      ],
    }),
  );

  const notices = await screen.findByRole("list", { name: "Notices" });
  expect(
    within(notices).getByText(
      /^rev’s workspace stopped: it went past the network use its place allows · /,
    ),
  ).toBeDefined();
  expect(within(notices).getByText(/^mira’s workspace stopped/)).toBeDefined();
});

test("names the bot of each stop for a disk it filled", async () => {
  show(async () =>
    usage({
      notices: [{ kind: "disk-full", at: "2026-12-09T11:00:00Z", bot: "rev" }],
    }),
  );

  const notices = await screen.findByRole("list", { name: "Notices" });
  expect(
    within(notices).getByText(
      /^rev’s workspace stopped: it filled its disk · /,
    ),
  ).toBeDefined();
});

test("shows no notice of run time or a plan's cap", async () => {
  show(async () =>
    usage({
      notices: [
        { kind: "stopped", at: "2026-12-09T10:00:00Z", bot: "" },
        { kind: "concurrent-bot-cap", at: "2026-12-09T10:00:00Z", bot: "rev" },
      ],
    }),
  );

  expect(
    await screen.findByText("No bot’s workspace was stopped this month."),
  ).toBeDefined();
  expect(screen.queryByText(/stopped$|was not run|plan/)).toBeNull();
});

test("says why the stops could not be read", async () => {
  show(async () => {
    throw new Error("forbidden");
  });

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the bot stops: forbidden",
  );
});

test("lists two stops of one bot, told on different days, each once", async () => {
  const error = vi.spyOn(console, "error").mockImplementation(() => {});
  show(async () =>
    usage({
      notices: [
        { kind: "disk-full", at: "2026-12-05T10:00:00Z", bot: "rev" },
        { kind: "disk-full", at: "2026-12-09T10:00:00Z", bot: "rev" },
      ],
    }),
  );
  const notices = await screen.findByRole("list", { name: "Notices" });
  expect(within(notices).getAllByText(/^rev’s workspace stopped/)).toHaveLength(
    2,
  );
  expect(error).not.toHaveBeenCalled();
  error.mockRestore();
});
