import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { CheckTasks } from "./CheckTasks";

afterEach(cleanup);

function show(send: (to: string, body: string) => Promise<void>) {
  render(<CheckTasks core={{ send }} to="reviewer" />);
}

const press = () =>
  userEvent.click(screen.getByRole("button", { name: "Check tasks now" }));

test("sends the bot the owner's chat that asks it to look at its tasks", async () => {
  const send = vi.fn(async (_to: string, _body: string) => {});
  show(send);

  await press();

  expect(send).toHaveBeenCalledTimes(1);
  const [to, body] = send.mock.calls[0];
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
