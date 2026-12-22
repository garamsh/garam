import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { CheckTasks } from "./CheckTasks";

afterEach(cleanup);

function show(checkTasks: (to: string, body: string) => Promise<void>) {
  render(<CheckTasks core={{ checkTasks }} to="reviewer" />);
}

const press = () =>
  userEvent.click(screen.getByRole("button", { name: "Check tasks now" }));

test("asks the bot to look at its tasks, by no send of the owner's words", async () => {
  const check = vi.fn(async (_to: string, _body: string) => {});
  show(check);

  await press();

  expect(check).toHaveBeenCalledTimes(1);
  const [to, body] = check.mock.calls[0];
  expect(to).toBe("reviewer");
  expect(body).toContain("tasks");
  expect((await screen.findByRole("status")).textContent).toBe(
    "Asked. The answer comes in the chat.",
  );
});

test("says why the ask did not go", async () => {
  show(async () => {
    throw new Error("the hub is closed");
  });

  await press();

  expect((await screen.findByRole("alert")).textContent).toContain(
    "the hub is closed",
  );
  expect(screen.queryByRole("status")).toBeNull();
});
