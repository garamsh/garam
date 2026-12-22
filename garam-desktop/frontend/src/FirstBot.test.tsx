import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { FirstBot } from "./FirstBot";
import { LoginState } from "./place";
import { stubCore } from "./stubCore";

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
