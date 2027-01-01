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
function pc(
  names = ["Slack", "HubSpot", "Notion", "Asana", "GitHub"],
  { state = "current", kept = [] as object[] } = {},
) {
  const addPublic = vi.fn<LibraryCalls["addPublic"]>(async () => {});
  const giveConnector = vi.fn(async (_id: string, _bot: string) => {});
  const createAutomation = vi.fn(async () => ({}) as never);
  const switched = vi.fn(async () => {});
  // The list the automation editor picks other tools from.
  const automationTools = vi.fn(async (_bot: string) => [
    { name: "web_search", connector: "", description: "" },
    ...names.flatMap((name) =>
      ["read", "write"].map((tool) => ({
        name: `c-${name.toLowerCase()}__${tool}`,
        connector: `c-${name.toLowerCase()}`,
        description: "",
      })),
    ),
  ]);
  const createBot = vi.fn<Core["createBot"]>(
    async () => ({ id: "made" }) as never,
  );
  const startConnectorSignIn = vi.fn();
  const library = {
    skills: async () => [
      { id: "sk", name: "Mail replies", summary: "", allBots: false, bots: [] },
      ...kept,
    ],
    // Every skill a role suggests, each named as its id.
    public: async () => ({
      state,
      items: ROLES.flatMap((role) => role.skills).map((id) => ({
        id,
        name: { ko: id, en: id },
        summary: { ko: "", en: "" },
        seen: `seen-${id}`,
      })),
    }),
    addPublic,
    switch: switched,
  } as unknown as LibraryCalls;
  const core = {
    ...stubCore({
      createBot,
      giveConnector,
      createAutomation,
      automationTools,
      startConnectorSignIn,
      connectors: async () => names.map(connector) as never,
    }),
    library,
  };
  return {
    core,
    createBot,
    giveConnector,
    createAutomation,
    automationTools,
    switched,
    addPublic,
  };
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
    expect(it.addPublic).not.toHaveBeenCalled();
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
        allow: {
          tools: ["c-hubspot__read", "c-hubspot__write"],
          outputs: [],
          all: false,
        },
      },
    },
  ]);
});

const box = (name: string) => screen.queryByRole("checkbox", { name });
const kept = (more: object) => ({
  id: "sk-refund",
  name: "Refunds",
  summary: "",
  kind: "public",
  source: { id: "support-refund" },
  allBots: false,
  bots: [],
  ...more,
});

async function support(it: ReturnType<typeof pc>) {
  await card(it.core);
  chooseRole(/^Customer support/);
  await act(async () => {});
}

test("adds the public skill the person selects, for the new bot alone", async () => {
  const it = pc();
  await support(it);
  expect(box("support-weekly")).not.toBeNull();
  expect(box("sales-quote")).toBeNull();
  fireEvent.click(box("support-refund")!);
  await create();

  expect(it.addPublic.mock.calls).toEqual([
    [
      { id: "support-refund", seen: "seen-support-refund" },
      { allBots: false, bots: ["made"] },
    ],
  ]);
  expect(it.switched).not.toHaveBeenCalled();
});

test("switches on a public skill the person keeps already, adding no second", async () => {
  const it = pc(undefined, { kept: [kept({})] });
  await support(it);
  expect(box("support-refund")).toBeNull();
  fireEvent.click(box("Refunds")!);
  await create();

  expect(it.switched.mock.calls).toEqual([["sk-refund", "made", true]]);
  expect(it.addPublic).not.toHaveBeenCalled();
});

test("does not suggest a skill every bot of theirs has", async () => {
  const it = pc(undefined, { kept: [kept({ allBots: true })] });
  await support(it);

  expect(box("Refunds")).toBeNull();
  expect(box("support-refund")).toBeNull();
  expect(box("support-weekly")).not.toBeNull();
});

test("suggests no skill from a list nothing can be added from", async () => {
  const it = pc(undefined, { state: "old" });
  await support(it);

  expect(box("support-refund")).toBeNull();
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

test("offers the connector a sign-in just made as one to select, and says so", async () => {
  const it = pc([]);
  let done = false;
  await card({
    ...it.core,
    openLink: () => {},
    connectors: async () => (done ? [connector("GitHub")] : []),
    startConnectorSignIn: async () => ({
      state: "done",
      signIn: {
        id: "s",
        provider: "github",
        userCode: "",
        verificationUri: "https://github.com/login/device",
        expiresAt: "",
      },
      detail: "",
    }),
    connectorSignInProgress: async () => {
      done = true;
      return { state: "done", connector: connector("GitHub") };
    },
  } as never);
  chooseRole(/^Engineering/);
  await act(async () => {});

  fireEvent.click(screen.getByRole("button", { name: "Connect GitHub" }));

  expect(await screen.findByText("Connected GitHub.")).toBeDefined();
  expect(screen.getByRole("checkbox", { name: "GitHub" })).toBeDefined();
  expect(screen.queryByRole("button", { name: "Connect GitHub" })).toBeNull();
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

const automationBox = () =>
  screen.getByRole<HTMLInputElement>("checkbox", { name: /Every / });
// The line under the automation's description.
const allowLine = () =>
  automationBox().closest("li")!.querySelector("span.block")?.textContent;
const allowed = (it: ReturnType<typeof pc>) =>
  (
    it.createAutomation.mock.calls as unknown as [
      { spec: { allow: unknown } },
    ][]
  )[0]![0].spec.allow;

// With every connector a role offers selected: the line shown before the
// automation is selected, and what the automation is then allowed.
const MAY: [string, string | undefined, string[], string[]][] = [
  ["Customer support", "Uses HubSpot", [], ["hubspot"]],
  ["Sales", "Uses HubSpot", [], ["hubspot"]],
  ["Bookkeeping", "Uses Notion", [], ["notion"]],
  [
    "Marketing",
    "Writes documents and uses Notion, Asana",
    ["document"],
    ["notion", "asana"],
  ],
  ["Recruiting", "Writes documents and uses Notion", ["document"], ["notion"]],
  ["Research", "Writes documents and uses Notion", ["document"], ["notion"]],
  [
    "Operations",
    "Works with tasks and uses Notion, Asana",
    ["todo"],
    ["notion", "asana"],
  ],
  ["Engineering", "Uses GitHub", [], ["github"]],
];

for (const [role, line, outputs, used] of MAY) {
  test(`allows the ${role} automation what its line says`, async () => {
    const it = pc();
    await card(it.core);
    chooseRole(new RegExp(`^${role}`));
    await act(async () => {});
    for (const box of screen.getAllByRole("checkbox")) {
      if (box !== automationBox()) fireEvent.click(box);
    }
    expect(allowLine()).toBe(line);
    fireEvent.click(automationBox());
    await create();

    expect(allowed(it)).toEqual({
      tools: used.flatMap((name) => [`c-${name}__read`, `c-${name}__write`]),
      outputs,
      all: false,
    });
  });
}

test("takes a connector out of what the automation may do as it is unselected", async () => {
  const it = pc();
  await card(it.core);
  chooseRole(/^Marketing/);
  await act(async () => {});
  expect(allowLine()).toBe("Writes documents");
  const notion = screen.getByRole("checkbox", { name: "Notion" });
  fireEvent.click(notion);
  expect(allowLine()).toBe("Writes documents and uses Notion");
  fireEvent.click(notion);
  expect(allowLine()).toBe("Writes documents");
  fireEvent.click(automationBox());
  await create();

  expect(allowed(it)).toEqual({ tools: [], outputs: ["document"], all: false });
  expect(it.automationTools).not.toHaveBeenCalled();
});

test("draws no line where the automation is allowed nothing", async () => {
  const it = pc();
  await card(it.core);
  chooseRole(/^Engineering/);
  await act(async () => {});

  expect(allowLine()).toBeUndefined();
});

// The list leaves a connector whose server did not answer out without an
// error, so both ways of not reading it are one.
for (const [how, broken] of [
  ["the list cannot be read", async () => Promise.reject(new Error("no hub"))],
  ["the connector's tools are left out of the list", async () => []],
] as const) {
  test(`makes no automation where ${how}, and tries it again`, async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const it = pc();
    it.automationTools.mockImplementationOnce(broken);
    await card(it.core);
    chooseRole(/^Engineering/);
    await act(async () => {});
    fireEvent.click(screen.getByRole("checkbox", { name: "GitHub" }));
    fireEvent.click(automationBox());
    await create();

    expect(it.createAutomation).not.toHaveBeenCalled();
    expect(it.giveConnector).toHaveBeenCalledOnce();
    cleanup();

    render(<PartsNotice bot="made" />);
    expect(
      screen.getByText(/The bot is created, but it did not get/).textContent,
    ).toMatch(/automation/i);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    });

    expect(allowed(it)).toEqual({
      tools: ["c-github__read", "c-github__write"],
      outputs: [],
      all: false,
    });
    expect(it.giveConnector).toHaveBeenCalledOnce();
    vi.restoreAllMocks();
  });
}
