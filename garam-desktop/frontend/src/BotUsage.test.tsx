import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotUsage } from "./BotUsage";
import type { BotUsage as Usage } from "./organization";

afterEach(cleanup);

const usage = (over: Partial<Usage>): Usage => ({
  period: "2026-12-01",
  hours: 20,
  limit: 100,
  state: "ok",
  notices: [],
  ...over,
});

const show = (answer: () => Promise<Usage>) =>
  render(<BotUsage core={{ botUsage: answer }} org="acme" />);

test("shows the hours against the limit and nothing more while ok", async () => {
  show(async () => usage({}));

  expect(await screen.findByText("20 of 100 hours this month")).toBeDefined();
  expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe(
    "20",
  );
  expect(screen.queryByRole("status")).toBeNull();
  expect(screen.queryByRole("list", { name: "Notices" })).toBeNull();
});

test("says so at the warning and lists what the organization was told", async () => {
  show(async () =>
    usage({
      hours: 85,
      state: "warning",
      notices: [{ kind: "warning", at: "2026-12-05T10:00:00Z" }],
    }),
  );

  expect((await screen.findByRole("status")).textContent).toBe(
    "Close to the limit.",
  );
  const notices = screen.getByRole("list", { name: "Notices" });
  expect(within(notices).getByText(/^Warning · /)).toBeDefined();
});

test("says the bots are stopped at the limit", async () => {
  show(async () =>
    usage({
      hours: 100,
      state: "limit",
      notices: [
        { kind: "limit", at: "2026-12-09T10:00:00Z" },
        { kind: "stopped", at: "2026-12-09T10:00:01Z" },
      ],
    }),
  );

  expect((await screen.findByRole("status")).textContent).toContain(
    "bots are stopped until next month",
  );
  expect(screen.getByText(/^Limit reached · /)).toBeDefined();
  expect(
    screen.getByText(/^Bots stopped: the month’s run time was used up · /),
  ).toBeDefined();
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

test("names the bot of each refusal past the plan's cap of concurrent bots", async () => {
  show(async () =>
    usage({
      notices: [
        { kind: "concurrent-bot-cap", at: "2026-12-09T10:00:00Z", bot: "rev" },
      ],
    }),
  );

  const notices = await screen.findByRole("list", { name: "Notices" });
  expect(
    within(notices).getByText(
      /^rev was not run: the plan admits no more concurrent bots · /,
    ),
  ).toBeDefined();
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
      /^rev’s workspace stopped: it filled the disk the plan gives it · /,
    ),
  ).toBeDefined();
});

test("says why the usage could not be read and shows no numbers", async () => {
  show(async () => {
    throw new Error("forbidden");
  });

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the bot usage: forbidden",
  );
  expect(screen.queryByRole("progressbar")).toBeNull();
});

test("lists two notices of one kind, told on different days, each once", async () => {
  const error = vi.spyOn(console, "error").mockImplementation(() => {});
  show(async () =>
    usage({
      state: "warning",
      notices: [
        { kind: "warning", at: "2026-12-05T10:00:00Z" },
        { kind: "warning", at: "2026-12-09T10:00:00Z" },
      ],
    }),
  );
  const notices = await screen.findByRole("list", { name: "Notices" });
  expect(within(notices).getAllByText(/^Warning · /)).toHaveLength(2);
  expect(error).not.toHaveBeenCalled();
  error.mockRestore();
});
