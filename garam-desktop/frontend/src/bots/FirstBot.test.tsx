import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { FirstBot } from "./FirstBot";
import { LoginState } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { catalog } from "../testing/stubSettings";

afterEach(cleanup);

test("shows how to install Claude Code after the first bot on a PC without it", async () => {
  const created = vi.fn();
  const core = stubCore({
    engines: async () => [],
    workspaceDefault: async () => undefined as never,
    createBot: async () => ({ id: "b", name: "Sol" }) as never,
    login: async () => ({
      state: LoginState.LoginRead,
      login: { harness: "claude-code", state: "notInstalled" },
      detail: "",
    }),
  });
  render(<FirstBot core={core} created={created} />);

  const name = screen.getByRole("textbox");
  fireEvent.change(name, { target: { value: "Sol" } });
  fireEvent.submit(name.closest("form")!);

  expect(
    await screen.findByRole("button", { name: "Check again" }),
  ).toBeDefined();
  expect(created).not.toHaveBeenCalled();
});

test("makes the first bot on an engine a bot can be made on", async () => {
  const createBot = vi.fn(async () => ({ id: "b", name: "Sol" }) as never);
  const core = stubCore({
    // pi first, so that it would be taken were it offered.
    engines: async () =>
      catalog
        .filter((each) => each.id === "pi" || each.id === "codex")
        .reverse()
        .map((each) => ({ ...each, installed: true })),
    workspaceDefault: async () => undefined as never,
    createBot,
  });
  render(<FirstBot core={core} created={() => {}} />);

  const name = screen.getByRole("textbox");
  fireEvent.change(name, { target: { value: "Sol" } });
  fireEvent.submit(name.closest("form")!);

  await waitFor(() => expect(createBot).toHaveBeenCalledOnce());
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({ harness: "codex" }),
  );
});
