import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type { EngineFetch } from "../core/place";
import { LanguageProvider } from "../i18n";
import { stubCore } from "../testing/stubCore";
import { type FetchPort, GetEngine } from "./GetEngine";

beforeEach(() => localStorage.clear());
afterEach(cleanup);

const claude = { id: "claude-code", name: "Claude Code" };

const stands = (over: Partial<EngineFetch> = {}): EngineFetch => ({
  harness: "claude-code",
  installed: false,
  size: 200_000_000,
  fetching: false,
  done: 0,
  failure: "",
  ...over,
});

function port(answers: () => EngineFetch[]) {
  return {
    engineFetches: vi.fn(async () => answers()),
    fetchEngine: vi.fn(async () => {}),
    stopFetchingEngine: vi.fn(async () => {}),
    openLink: vi.fn(),
  } satisfies FetchPort;
}

const draw = (node: React.ReactNode) =>
  render(<LanguageProvider core={stubCore({})}>{node}</LanguageProvider>);

test("fetches nothing before the person presses", async () => {
  const p = port(() => [stands()]);
  draw(<GetEngine port={p} engine={claude} />);
  await screen.findByText(/^200\sMB from Anthropic\.$/);
  expect(p.fetchEngine).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Download" }));
  expect(p.fetchEngine).toHaveBeenCalledWith("claude-code");
});

test("says how far a fetch is and stops it", async () => {
  const p = port(() => [stands({ fetching: true, done: 78_000_000 })]);
  draw(<GetEngine port={p} engine={claude} />);
  await screen.findByText(/^78\sMB of 200\sMB$/);
  expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe(
    "39",
  );
  fireEvent.click(screen.getByRole("button", { name: "Stop" }));
  expect(p.stopFetchingEngine).toHaveBeenCalledWith("claude-code");
});

test("offers no stop while it installs", async () => {
  const p = port(() => [stands({ fetching: true, done: 200_000_000 })]);
  draw(<GetEngine port={p} engine={claude} />);
  await screen.findByText("Installing…");
  expect(screen.queryByRole("button", { name: "Stop" })).toBeNull();
  expect(screen.queryByRole("progressbar")).toBeNull();
});

test.each([
  ["network", /no internet connection/],
  ["noSpace", /doesn’t have enough free room/],
  ["unverified", /couldn’t verify/],
  ["failed", "Claude Code didn’t finish downloading. Try again."],
])("says why a fetch failed: %s", async (failure, words) => {
  const p = port(() => [stands({ failure })]);
  draw(<GetEngine port={p} engine={claude} />);
  expect((await screen.findByRole("alert")).textContent).toMatch(words);
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(p.fetchEngine).toHaveBeenCalled();
});

test("links both terms of Codex", async () => {
  const p = port(() => [stands({ harness: "codex" })]);
  draw(<GetEngine port={p} engine={{ id: "codex", name: "Codex" }} />);
  await screen.findByText(/^200\sMB for Codex and its companion program\.$/);
  fireEvent.click(screen.getByRole("button", { name: "OpenAI terms" }));
  fireEvent.click(
    screen.getByRole("button", { name: "Companion program license" }),
  );
  expect(p.openLink.mock.calls.flat()).toEqual([
    "https://openai.com/policies/",
    "https://github.com/agentclientprotocol/codex-acp/blob/main/LICENSE",
  ]);
});

test("goes on to what comes after once the engine is there", async () => {
  let answer = stands();
  const p = port(() => [answer]);
  const installed = vi.fn();
  const press = vi.fn();
  draw(
    <GetEngine
      port={p}
      engine={claude}
      onInstalled={installed}
      after={{ word: "getEngine.done", label: "Sign in", press }}
    />,
  );
  await screen.findByRole("button", { name: "Download" });
  answer = stands({ installed: true });
  fireEvent.click(screen.getByRole("button", { name: "Download" }));
  await waitFor(() => expect(installed).toHaveBeenCalledTimes(1));
  expect(screen.queryByRole("button", { name: /terms/ })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(press).toHaveBeenCalled();
});

test("goes away where nothing comes after", async () => {
  const p = port(() => [stands({ installed: true })]);
  draw(<GetEngine port={p} engine={claude} />);
  await waitFor(() => expect(p.engineFetches).toHaveBeenCalled());
  expect(screen.queryByRole("group")).toBeNull();
});
