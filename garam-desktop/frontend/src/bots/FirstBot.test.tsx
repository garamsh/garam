import {
  act,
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

const holding = (...ids: string[]) =>
  catalog.map((each) => ({ ...each, installed: ids.includes(each.id) }));

test("names the engine the first bot is made on", async () => {
  const core = stubCore({
    engines: async () => holding("codex"),
    workspaceDefault: async () => undefined as never,
  });
  render(<FirstBot core={core} created={() => {}} />);

  expect(await screen.findByText("AI: Codex")).toBeDefined();
  expect(
    screen.getByText("Claude Code isn’t installed on this PC."),
  ).toBeDefined();
});

test("makes no first bot on a PC with no engine, until one is installed", async () => {
  let held: string[] = [];
  const createBot = vi.fn(async () => ({ id: "b", name: "Sol" }) as never);
  const core = stubCore({
    engines: async () => holding(...held),
    workspaceDefault: async () => undefined as never,
    createBot,
  });
  render(<FirstBot core={core} created={() => {}} />);
  const name = screen.getByRole("textbox");
  fireEvent.change(name, { target: { value: "Sol" } });
  await screen.findByText(/sudo npm install -g/);
  await act(async () => {
    fireEvent.submit(name.closest("form")!);
  });
  expect(createBot).not.toHaveBeenCalled();

  held = ["claude-code"];
  await act(async () => {
    fireEvent.click(screen.getAllByRole("button", { name: "Check again" })[0]!);
  });
  await act(async () => {
    fireEvent.submit(name.closest("form")!);
  });

  await waitFor(() => expect(createBot).toHaveBeenCalledOnce());
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({ harness: "claude-code" }),
  );
});

// A Mac with no engine fetched yet.
function lacking() {
  const mac = { installed: false, fetching: false };
  const createBot = vi.fn(async () => ({ id: "b", name: "Sol" }) as never);
  const fetchEngine = vi.fn(async () => {
    mac.fetching = true;
  });
  const core = stubCore({
    engines: async () =>
      catalog.slice(0, 1).map((each) => ({
        ...each,
        fetched: true,
        installed: mac.installed,
      })),
    engineFetches: async () => [
      {
        harness: "claude-code",
        installed: mac.installed,
        size: 200_000_000,
        fetching: mac.fetching,
        done: 0,
        failure: "",
      },
    ],
    fetchEngine,
    workspaceDefault: async () => undefined as never,
    createBot,
  });
  return { mac, createBot, fetchEngine, core };
}

const enter = (value: string) => {
  const name = screen.getByRole("textbox");
  fireEvent.change(name, { target: { value } });
  fireEvent.submit(name.closest("form")!);
};

test("keeps the first bot's name on a Mac and makes it once an engine is fetched", async () => {
  const { mac, createBot, fetchEngine, core } = lacking();
  render(<FirstBot core={core} created={() => {}} />);
  await screen.findByRole("button", { name: "Download" });

  enter("Sol");
  expect(
    await screen.findByText(
      "Your bot’s name is kept. Download an AI to create the bot.",
    ),
  ).toBeDefined();
  expect(fetchEngine).not.toHaveBeenCalled();
  expect(createBot).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: "Download" }));
  await screen.findByText("You’ll sign in once it’s downloaded.");
  mac.installed = true;

  await waitFor(() => expect(createBot).toHaveBeenCalledOnce(), {
    timeout: 3000,
  });
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({ name: "Sol", harness: "claude-code" }),
  );
});

test("makes no bot by itself where Enter was never pressed", async () => {
  const { mac, createBot, core } = lacking();
  render(<FirstBot core={core} created={() => {}} />);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "Sol" } });
  fireEvent.click(await screen.findByRole("button", { name: "Download" }));
  mac.installed = true;

  await screen.findByText("AI: Claude Code", undefined, { timeout: 3000 });
  expect(createBot).not.toHaveBeenCalled();
});
