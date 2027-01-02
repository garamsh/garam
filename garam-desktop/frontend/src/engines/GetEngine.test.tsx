import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type { EngineFetch } from "../core/place";
import { LanguageProvider } from "../i18n";
import { DaemonAnsweredContext } from "../lib/useDaemonRead";
import { stubCore } from "../testing/stubCore";
import { catalog } from "../testing/stubSettings";
import { type FetchPort, GetEngine } from "./GetEngine";
import { InstallOrGet } from "./InstallOrGet";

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
  maker: "Anthropic",
  license: "Their terms",
  terms: "https://example.com/terms",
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
  ["refused", /couldn’t be downloaded from where it’s kept/],
  ["failed", "Claude Code didn’t finish downloading. Try again."],
])("says why a fetch failed: %s", async (failure, words) => {
  const p = port(() => [stands({ failure })]);
  draw(<GetEngine port={p} engine={claude} />);
  expect((await screen.findByRole("alert")).textContent).toMatch(words);
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(p.fetchEngine).toHaveBeenCalled();
});

test("draws the maker, the license and the terms the place gives", async () => {
  const p = port(() => [
    stands({
      harness: "codex",
      maker: "OpenAI (Codex), OpenJS Foundation (Node.js)",
      license: "Apache-2.0 (Codex), MIT (Node.js)",
      terms: "https://example.com/codex",
    }),
  ]);
  draw(<GetEngine port={p} engine={{ id: "codex", name: "Codex" }} />);
  await screen.findByText(/^200\sMB for Codex and its companion program\.$/);
  expect(
    screen.getByText(
      "OpenAI (Codex), OpenJS Foundation (Node.js) · Apache-2.0 (Codex), MIT (Node.js)",
    ),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Terms" }));
  expect(p.openLink.mock.calls).toEqual([["https://example.com/codex"]]);
});

test("says a press that the place did not take", async () => {
  const p = port(() => [stands()]);
  p.fetchEngine.mockRejectedValueOnce(new Error("no answer"));
  draw(<GetEngine port={p} engine={claude} />);
  fireEvent.click(await screen.findByRole("button", { name: "Download" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Claude Code didn’t finish downloading. Try again.",
  );
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
});

test("says a stop that the place did not take", async () => {
  const p = port(() => [stands({ fetching: true, done: 78_000_000 })]);
  p.stopFetchingEngine.mockRejectedValueOnce(new Error("no answer"));
  draw(<GetEngine port={p} engine={claude} />);
  fireEvent.click(await screen.findByRole("button", { name: "Stop" }));
  await screen.findByRole("alert");
});

test("says to update where the place fetches none", async () => {
  const p = port(() => []);
  draw(<GetEngine port={p} engine={claude} />);
  await screen.findByText("Update garam to the latest version to download it.");
  expect(screen.queryByRole("button")).toBeNull();
});

test("is cancelled while nothing is being fetched", async () => {
  const cancel = vi.fn();
  const p = port(() => [stands()]);
  draw(<GetEngine port={p} engine={claude} cancel={cancel} />);
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));
  expect(cancel).toHaveBeenCalled();
});

test("tells of an engine that is there on the first answer, once", async () => {
  const p = port(() => [stands({ installed: true })]);
  const installed = vi.fn();
  draw(<GetEngine port={p} engine={claude} onInstalled={installed} />);
  await waitFor(() => expect(p.engineFetches).toHaveBeenCalledTimes(2), {
    timeout: 3000,
  });
  expect(installed).toHaveBeenCalledTimes(1);
});

test("tells again where what the engine changed could not be read", async () => {
  const p = port(() => [stands({ installed: true })]);
  const installed = vi.fn(async () => {});
  installed.mockRejectedValueOnce(new Error("no answer"));
  draw(<GetEngine port={p} engine={claude} onInstalled={installed} />);
  await waitFor(() => expect(installed).toHaveBeenCalledTimes(2), {
    timeout: 3000,
  });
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
  expect(screen.queryByRole("button", { name: "Terms" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(press).toHaveBeenCalled();
});

test("goes away where nothing comes after", async () => {
  const p = port(() => [stands({ installed: true })]);
  draw(<GetEngine port={p} engine={claude} />);
  await waitFor(() => expect(p.engineFetches).toHaveBeenCalled());
  expect(screen.queryByRole("group")).toBeNull();
});

// Neither the command nor the row stands until the place says which.
test("asks again which of the two stands where the place did not answer", async () => {
  const p = port(() => [stands()]);
  let up = false;
  const engines = async () => {
    if (!up) throw new Error("no answer");
    return catalog.slice(0, 1).map((each) => ({ ...each, fetched: true }));
  };
  const both = { ...p, engines };
  const at = (answered: number) => (
    <LanguageProvider core={stubCore({})}>
      <DaemonAnsweredContext.Provider value={answered}>
        <InstallOrGet
          port={both}
          harness="claude-code"
          onInstalled={() => {}}
          frame={(row) => row}
          install={<p>by hand</p>}
        />
      </DaemonAnsweredContext.Provider>
    </LanguageProvider>
  );
  const drawn = render(at(1));
  await act(async () => {});
  expect(screen.queryByText("by hand")).toBeNull();

  up = true;
  drawn.rerender(at(2));

  await screen.findByRole("button", { name: "Download" });
});
