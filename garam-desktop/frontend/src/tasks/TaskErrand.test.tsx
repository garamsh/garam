// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import type { CoworkCore } from "../core/coworkCore";
import type { TaskCalls } from "../core/tasks";
import { AccountsOpener } from "../lib/accountsOpener";
import { TaskErrand } from "./TaskErrand";

afterEach(cleanup);

const sam = { id: "grn:user:sam", name: "Sam", bot: false };
const jin = { id: "grn:user-sam/iam/bot/jin", name: "Jin" };

const task = {
  org: "acme",
  id: "t",
  status: "planned",
  assignee: sam,
  mine: true,
  mayErrand: "yes",
  last: { id: "m", move: "assign", at: "2027-01-01T09:00:00Z" },
  errand: { id: "e", bot: jin, owner: sam, state: "waiting" },
} as unknown as worktask.Task;

const core = {
  coworkSpace: () => ({ taskPeople: async () => [], tree: async () => [] }),
} as unknown as CoworkCore;

const draw = (bot: Partial<document.ErrandBot>, open = vi.fn()) => {
  const calls = {
    errandBots: async () => [{ grn: jin.id, name: "Jin", off: false, ...bot }],
  } as unknown as TaskCalls;
  render(
    <AccountsOpener.Provider value={open}>
      <TaskErrand
        core={core}
        calls={calls}
        task={task}
        changed={() => {}}
        openPage={() => {}}
      />
    </AccountsOpener.Provider>,
  );
  return open;
};

test("a bot with no sign-in says so and leads to it", async () => {
  const open = draw({ unable: "signInNeeded" });
  expect(
    await screen.findByText("Sign in to this bot’s AI to get it started."),
  ).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(open).toHaveBeenCalledWith("claude-code");
});

test("a bot of a PC that is off names the PC", async () => {
  draw({ elsewhere: true, status: "offline", pc: "Study" });
  expect(
    await screen.findByText("It starts when Study is turned on."),
  ).toBeTruthy();
});
