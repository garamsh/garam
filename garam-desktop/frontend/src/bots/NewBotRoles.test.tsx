import { ROLES } from "@garam/design/roles/catalog";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { type Core } from "../core/place";
import type { LibraryCalls } from "../core/skillLibrary";
import { chooseRole } from "../testing/chooseRole";
import { stubCore } from "../testing/stubCore";
import { NewBotCard } from "./NewBotCard";
import { PartsNotice } from "./PartsNotice";

stubLocalStorage();

// jsdom lays nothing out; the model list asks for both.
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView = () => {};

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const connector = (name: string) => ({
  id: `c-${name.toLowerCase()}`,
  name,
  provider: name === "GitHub" ? "github" : "",
  bots: [],
  tools: [],
});

// A PC that holds every service a role suggests, and a skill of the
// person's own, so that there is something to give by mistake.
function pc(names = ["Slack", "HubSpot", "Notion", "Asana", "GitHub"]) {
  const giveConnector = vi.fn(async (_id: string, _bot: string) => {});
  const createAutomation = vi.fn(async () => ({}) as never);
  const switched = vi.fn(async () => {});
  const createBot = vi.fn<Core["createBot"]>(
    async () => ({ id: "made" }) as never,
  );
  const startConnectorSignIn = vi.fn();
  const library = {
    skills: async () => [
      { id: "sk", name: "Mail replies", summary: "", allBots: false, bots: [] },
    ],
    switch: switched,
  } as unknown as LibraryCalls;
  const core = {
    ...stubCore({
      createBot,
      giveConnector,
      createAutomation,
      startConnectorSignIn,
      connectors: async () => names.map(connector) as never,
    }),
    library,
  };
  return { core, createBot, giveConnector, createAutomation, switched };
}

async function card(core: ReturnType<typeof pc>["core"]) {
  const created = vi.fn();
  render(<NewBotCard core={core} created={created} openAccounts={() => {}} />);
  await act(async () => {});
  return created;
}

const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const create = async () =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Create bot" }));
  });

for (const role of ROLES) {
  test(`the ${role.name.en} role alone gives a bot nothing`, async () => {
    const it = pc();
    await card(it.core);
    chooseRole(
      role.key === "custom" ? undefined : new RegExp(`^${role.name.en}`),
    );
    await act(async () => {});
    fill("Name", "Ada");
    if (role.key === "custom") fill("Instructions", "Keep my week");
    for (const box of screen.queryAllByRole<HTMLInputElement>("checkbox")) {
      expect(box.checked).toBe(false);
    }
    await create();

    expect(it.createBot).toHaveBeenCalledOnce();
    expect(it.createBot.mock.calls[0]![0]).toMatchObject({ internet: null });
    expect(it.giveConnector).not.toHaveBeenCalled();
    expect(it.switched).not.toHaveBeenCalled();
    expect(it.createAutomation).not.toHaveBeenCalled();
  });
}

// The control: what the person selects is given, and only that.
test("gives a bot what the person selected and nothing else", async () => {
  const it = pc();
  await card(it.core);
  chooseRole(/^Customer support/);
  await act(async () => {});
  fireEvent.click(screen.getByRole("checkbox", { name: "HubSpot" }));
  fireEvent.click(screen.getByRole("checkbox", { name: /Every weekday/ }));
  await create();

  expect(it.giveConnector.mock.calls).toEqual([["c-hubspot", "made"]]);
  expect(it.switched).not.toHaveBeenCalled();
  expect(it.createAutomation).toHaveBeenCalledOnce();
  expect(it.createAutomation.mock.calls[0]).toMatchObject([
    {
      spec: {
        bot: "made",
        allow: { tools: [], outputs: [], all: false },
      },
    },
  ]);
});

test("drops the first automation when another role is chosen, and keeps what was written", async () => {
  const it = pc();
  await card(it.core);
  chooseRole(/^Customer support/);
  await act(async () => {});
  fill("Name", "Ada");
  fireEvent.click(screen.getByRole("checkbox", { name: /Every weekday/ }));
  fireEvent.click(screen.getByRole("button", { name: "Change" }));
  chooseRole(/^Sales/);

  expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("Ada");
  expect(
    (screen.getByLabelText("Instructions") as HTMLTextAreaElement).value,
  ).toBe(ROLES.find((role) => role.key === "sales")!.instructions!.en);
  await create();

  expect(it.createAutomation).not.toHaveBeenCalled();
});

test("offers a sign-in only for a service the app can sign in to", async () => {
  const it = pc([]);
  await card(it.core);
  chooseRole(/^Engineering/);
  await act(async () => {});

  expect(screen.getByRole("button", { name: "Connect GitHub" })).toBeDefined();
  expect(screen.queryByRole("checkbox", { name: "GitHub" })).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Change" }));
  chooseRole(/^Sales/);
  expect(screen.queryByText("HubSpot")).toBeNull();
});

// A personal bot has no Slack, so none is suggested even where the owner
// keeps a connector of that name.
test("suggests no Slack to a personal bot", async () => {
  const it = pc();
  await card(it.core);
  chooseRole(/^Customer support/);
  await act(async () => {});

  expect(screen.queryByRole("checkbox", { name: "Slack" })).toBeNull();
  expect(screen.getByRole("checkbox", { name: "Notion" })).toBeDefined();
});

test("says what the bot did not get and tries that again, making no second bot", async () => {
  const it = pc();
  it.giveConnector.mockRejectedValueOnce(new Error("no keyring"));
  const created = await card(it.core);
  chooseRole(/^Customer support/);
  await act(async () => {});
  fireEvent.click(screen.getByRole("checkbox", { name: "HubSpot" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "Notion" }));
  await create();

  expect(created).toHaveBeenCalledOnce();
  expect(it.giveConnector).toHaveBeenCalledTimes(2);
  cleanup();

  render(<PartsNotice bot="made" />);
  expect(
    screen.getByText("The bot is created, but it did not get HubSpot."),
  ).toBeDefined();
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  });

  expect(it.giveConnector.mock.calls.slice(2)).toEqual([["c-hubspot", "made"]]);
  expect(it.createBot).toHaveBeenCalledOnce();
  expect(screen.queryByText(/did not get/)).toBeNull();
});

test("makes no bot under a name another of theirs holds", async () => {
  const it = pc();
  it.core.participants = async () =>
    [{ id: "ada", kind: "bot", name: "Ada" }] as never;
  await card(it.core);
  chooseRole();
  fill("Name", "Ada");
  fill("Instructions", "Keep my week");
  await act(async () => {});

  expect(screen.getByText("Another bot has this name.")).toBeDefined();
  await create();
  expect(it.createBot).not.toHaveBeenCalled();

  fill("Name", "Ada 2");
  await create();
  expect(it.createBot).toHaveBeenCalledOnce();
});
