// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { AccountsOpener } from "../lib/accountsOpener";
import { BotBlocked } from "./BotBlocked";

afterEach(cleanup);

test("a bot waiting for a sign-in leads to its AI's accounts", () => {
  const open = vi.fn();
  render(
    <AccountsOpener.Provider value={open}>
      <BotBlocked
        state={{ kind: "notReady", sentence: "x", signIn: true }}
        harness="codex"
      />
    </AccountsOpener.Provider>,
  );
  expect(
    screen.getByText("Sign in to this bot’s AI to get it started."),
  ).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(open).toHaveBeenCalledWith("codex");
});

test("says why another bot is not ready, with no sign-in", () => {
  render(
    <BotBlocked
      state={{ kind: "notReady", sentence: "Waiting for its workspace" }}
      harness="codex"
    />,
  );
  expect(screen.getByText("Waiting for its workspace")).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

test("says nothing of a bot that is ready", () => {
  const { container } = render(
    <BotBlocked state={{ kind: "ready", sentence: "x" }} harness="codex" />,
  );
  expect(container.textContent).toBe("");
});
