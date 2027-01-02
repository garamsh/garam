import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { LanguageProvider } from "../i18n";
import { NewBotCard } from "./NewBotCard";
import { Advice, type Core, ListingState, LoginState } from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import { chooseRole } from "../testing/chooseRole";
import { stubCore } from "../testing/stubCore";
import { catalog } from "../testing/stubSettings";
import type { WorkspaceKind } from "./workspaceKind";
import { type Secret, SecretKind, SecretProvider } from "../core/hub";
import { ConnectorsOpener } from "../lib/connectorsOpener";

stubLocalStorage();

const openAccounts = vi.fn();

// jsdom lays nothing out; the model list asks for both.
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView = () => {};

afterEach(() => {
  cleanup();
  openAccounts.mockClear();
  localStorage.clear();
});

test("words the worker model in Korean where the account speaks it", async () => {
  const core = stubCore({
    login: async () => ({
      state: LoginState.LoginRead,
      detail: "",
      login: { harness: "claude-code", state: "loggedIn", account: "a@b.c" },
    }),
  });
  const language = {
    language: vi.fn(async () => "ko"),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={language as never}>
      <NewBotCard
        core={core}
        created={() => {}}
        openAccounts={openAccounts}
        cancel={() => {}}
      />
    </LanguageProvider>,
  );

  expect(
    await screen.findByRole("heading", { level: 1, name: "새 봇" }),
  ).toBeDefined();
  chooseRole();
  for (const label of ["이름", "지침"]) {
    expect(screen.getByLabelText(label)).toBeDefined();
  }
  expect(screen.getByRole("button", { name: "만들기" })).toBeDefined();
  expect(screen.getByRole("button", { name: "취소" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "추가 설정" }));
  expect(screen.getByLabelText("무엇을 위한 봇입니까?")).toBeDefined();

  const model = await screen.findByRole("combobox", { name: "모델" });
  expect(model.textContent).toContain("Claude Code 기본값");
  expect(screen.getByLabelText("접속할 수 있는 다른 사이트")).toBeDefined();
  expect(
    screen.getByLabelText("작업 사이에도 파일과 기억을 유지합니다"),
  ).toBeDefined();
  const worker = screen.getByRole("combobox", { name: "작업에 쓸 모델" });
  expect(worker.textContent).toContain("봇의 모델과 같게 합니다");
});

// A card on a PC whose only engine is Codex, in the language given.
function codexCard(core: Core, language = "en") {
  const languages = {
    language: vi.fn(async () => language),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={languages as never}>
      <NewBotCard
        core={core}
        created={() => {}}
        openAccounts={openAccounts}
        cancel={() => {}}
      />
    </LanguageProvider>,
  );
  chooseRole();
}

const codexOnly = async () => catalog.filter((each) => each.id === "codex");

test("leads to the AI accounts for a Codex bot, with no command to run", async () => {
  codexCard(stubCore({ engines: codexOnly }));

  expect(
    await screen.findByText(
      "This bot works on this PC’s Codex account. If you have not signed in yet, sign in under AI accounts in Settings.",
    ),
  ).toBeDefined();
  expect(screen.queryByText(/codex login/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Open AI accounts" }));
  expect(openAccounts).toHaveBeenCalledOnce();
  expect(screen.queryByText(/engine-login/)).toBeNull();
  expect(screen.queryByRole("button", { name: /login$/ })).toBeNull();
});

test("says the same in Korean", async () => {
  codexCard(stubCore({ engines: codexOnly }), "ko");
  expect(
    await screen.findByText(
      "이 봇은 이 PC의 Codex 계정으로 일합니다. 아직 로그인하지 않았다면 설정의 AI 계정에서 로그인하세요.",
    ),
  ).toBeDefined();
  expect(screen.getByRole("button", { name: "AI 계정 열기" })).toBeDefined();
});

test("names the command of an engine the app does not sign in", async () => {
  codexCard(
    stubCore({
      engines: async () =>
        catalog
          .filter((each) => each.id === "antigravity")
          // As it is once the catalog names its hosts.
          .map((each) => ({ ...each, installed: true, hosts: ["a.example"] })),
    }),
  );
  expect(await screen.findByText(/run “agy”/)).toBeDefined();
  expect(screen.queryByRole("button", { name: "Open AI accounts" })).toBeNull();
});

test("asks for the model of an opencode bot, which runs on a model key alone, before it is made", async () => {
  const createBot = vi.fn<Core["createBot"]>(async () => ({}) as never);
  codexCard(
    stubCore({
      createBot,
      engines: async () =>
        catalog
          .filter((each) => each.id === "opencode")
          .map((each) => ({ ...each, installed: true })),
    }),
  );
  expect(
    await screen.findByText(
      "opencode runs on a model key, not on your login. The free models of opencode need no key.",
    ),
  ).toBeDefined();
  expect(screen.queryByText(/opencode auth login/)).toBeNull();
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Loa" } });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Plans my week" },
  });
  const create = screen.getByRole<HTMLButtonElement>("button", {
    name: "Create bot",
  });
  expect(create.disabled).toBe(true);
  expect(screen.getByText("Choose a model.")).toBeDefined();

  fireEvent.click(screen.getByRole("combobox", { name: "Model" }));
  expect(
    screen.getAllByRole("option").map((option) => option.textContent),
  ).toEqual(["big-pickle", "one-free"]);
  fireEvent.click(screen.getByRole("option", { name: /big-pickle/ }));
  fireEvent.click(create);

  await waitFor(() => expect(createBot).toHaveBeenCalledOnce());
  // The card forgets what was written once the bot is made.
  await act(async () => {});
  expect(createBot.mock.calls[0]![0]).toMatchObject({
    harness: "opencode",
    model: "opencode/big-pickle",
  });
});

test("makes an opencode bot on a free model, whose tasks run on none that needs a key", async () => {
  const createBot = vi.fn<Core["createBot"]>(async () => ({}) as never);
  codexCard(
    stubCore({
      createBot,
      secrets: async () => [workKey],
      giveSecret: async () => {},
      engines: async () =>
        catalog
          .filter((each) => each.id === "opencode")
          .map((each) => ({ ...each, installed: true })),
    }),
  );
  await screen.findByText(/opencode runs on a model key/);
  fireEvent.change(await screen.findByRole("combobox", { name: "Model key" }), {
    target: { value: "work" },
  });
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Loa" } });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Plans my week" },
  });
  const choose = (field: string, model: RegExp) => {
    fireEvent.click(screen.getByRole("combobox", { name: field }));
    const list = within(screen.getByRole("listbox"));
    const offered = list
      .getAllByRole("option")
      .map((option) => option.textContent);
    fireEvent.click(list.getByRole("option", { name: model }));
    return offered;
  };
  fireEvent.click(screen.getByRole("button", { name: /More/ }));
  choose("Model for its tasks", /Sonnet 5.5/);
  choose("Model", /big-pickle/);

  expect(screen.getByText(/This model is free and needs no key/)).toBeDefined();
  expect(screen.queryByText(/opencode runs on a model key/)).toBeNull();
  expect(choose("Model for its tasks", /one-free/)).toEqual([
    "Same as its model",
    "big-pickle",
    "one-free",
  ]);
  choose("Model for its tasks", /Same as/);
  fireEvent.click(screen.getByRole("button", { name: "Create bot" }));

  await waitFor(() => expect(createBot).toHaveBeenCalledOnce());
  await act(async () => {});
  expect(createBot.mock.calls[0]![0]).toMatchObject({
    harness: "opencode",
    model: "opencode/big-pickle",
    workerModel: "",
  });
});

test("names no login of this PC for a Codex bot that works apart from it", async () => {
  const workspaceDefault = vi.fn(async () => "microvm" as WorkspaceKind);
  codexCard(
    stubCore({
      engines: codexOnly,
      workspaceDefault,
    }),
  );
  await screen.findByRole("button", { name: "Create bot" });
  await waitFor(() => expect(workspaceDefault).toHaveBeenCalled());
  await act(async () => {});
  expect(screen.queryByText(/this PC’s Codex account/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Open AI accounts" })).toBeNull();
});

// The card in English over core, with the window's place state.
function card(core: Core, place?: ListingState, cancel?: () => void) {
  render(
    <PlaceStateContext.Provider value={place}>
      <NewBotCard
        core={core}
        created={() => {}}
        openAccounts={openAccounts}
        cancel={cancel}
      />
    </PlaceStateContext.Provider>,
  );
  chooseRole();
}

test("says beside a Create that is off why it is off", async () => {
  card(
    stubCore({
      login: async () => ({
        state: LoginState.LoginRead,
        detail: "",
        login: { harness: "claude-code", state: "missing" },
      }),
    }),
    ListingState.ListingRead,
  );
  const create = await screen.findByRole("button", { name: "Create bot" });

  expect(create.hasAttribute("disabled")).toBe(true);
  expect(screen.getByText("Give it a name and instructions.")).toBeDefined();

  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Ada" },
  });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Keeps my week" },
  });

  expect(
    await screen.findByText("Sign in to Claude above first."),
  ).toBeDefined();
  expect(create.hasAttribute("disabled")).toBe(true);
});

test("says the service must run first, where it does not", async () => {
  card(stubCore(), ListingState.ListingDown);

  expect(
    await screen.findByText("Turn the bot service back on first, from Bots."),
  ).toBeDefined();
});

// The control: with every field filled, a login and the service
// running, nothing is said and Create is on.
test("says nothing beside a Create that is on", async () => {
  card(stubCore(), ListingState.ListingRead);
  fireEvent.change(await screen.findByLabelText("Name"), {
    target: { value: "Ada" },
  });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Keeps my week" },
  });

  await waitFor(() =>
    expect(
      screen
        .getByRole("button", { name: "Create bot" })
        .hasAttribute("disabled"),
    ).toBe(false),
  );
  expect(screen.queryByText(/first|Give it a name/)).toBeNull();
});

test("keeps what was written while another screen is shown, until cancelled", async () => {
  const cancel = vi.fn();
  card(stubCore(), ListingState.ListingRead, cancel);
  fireEvent.change(await screen.findByLabelText("Name"), {
    target: { value: "Ada" },
  });
  cleanup();

  card(stubCore(), ListingState.ListingRead, cancel);
  expect(
    ((await screen.findByLabelText("Name")) as HTMLInputElement).value,
  ).toBe("Ada");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  cleanup();

  card(stubCore(), ListingState.ListingRead, cancel);
  expect(
    ((await screen.findByLabelText("Name")) as HTMLInputElement).value,
  ).toBe("");
});

test("lists an installed engine with no host and offers no bot on it", async () => {
  const createBot = vi.fn<Core["createBot"]>(async () => ({}) as never);
  codexCard(
    stubCore({
      createBot,
      // pi first, so that it would be the default were it offered.
      engines: async () =>
        catalog
          .filter((each) => each.id === "pi" || each.id === "claude-code")
          .reverse()
          .map((each) => ({ ...each, installed: true })),
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: /More/ }));

  const choice = await screen.findByRole<HTMLSelectElement>("combobox", {
    name: "Engine",
  });
  expect(choice.value).toBe("claude-code");
  const pi = screen.getByRole<HTMLOptionElement>("option", {
    name: "pi (not ready yet)",
  });
  expect(pi.disabled).toBe(true);
});

// A PC whose catalog holds these engines alone as installed.
const holding = (...ids: string[]) =>
  catalog.map((each) => ({ ...each, installed: ids.includes(each.id) }));
const claudeInstall = "curl -fsSL https://claude.ai/install.sh | bash";

test("names the one engine a bot is made on, and says Claude Code is lacked", async () => {
  codexCard(stubCore({ engines: async () => holding("codex") }));

  expect(await screen.findByText("AI: Codex")).toBeDefined();
  expect(
    screen.getByText("Claude Code isn’t installed on this PC."),
  ).toBeDefined();
  expect(screen.getByText(claudeInstall)).toBeDefined();
  expect(screen.queryByText(/npm install/)).toBeNull();
});

const opencodeInstall = "curl -fsSL https://opencode.ai/install | bash";

test("says where opencode has to be where no bot can use the one on this PC", async () => {
  codexCard(
    stubCore({
      engines: async () =>
        holding("codex").map((each) =>
          each.id === "opencode"
            ? {
                ...each,
                missing: ["opencode"],
                elsewhere: true,
                advice: Advice.AdviceInstall,
              }
            : each,
        ),
    }),
  );

  expect(
    await screen.findByText(
      /opencode isn’t where garam’s bots can use it on this PC\. .*~\/\.opencode\/bin/i,
    ),
  ).toBeDefined();
  expect(screen.getByText(opencodeInstall)).toBeDefined();
});

test("says to install opencode again where what is at its place is refused", async () => {
  codexCard(
    stubCore({
      engines: async () =>
        holding("codex").map((each) =>
          each.id === "opencode"
            ? {
                ...each,
                missing: ["opencode"],
                advice: Advice.AdviceReinstall,
              }
            : each,
        ),
    }),
  );

  expect(
    await screen.findByText(
      /can’t use the ~\/\.opencode\/bin\/opencode on this PC\. .*Delete it/,
    ),
  ).toBeDefined();
  expect(screen.getByText(opencodeInstall)).toBeDefined();
});

test("makes no bot on a PC with no engine, until one is installed", async () => {
  let held: string[] = [];
  codexCard(stubCore({ engines: async () => holding(...held) }));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "Loa" },
  });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Plans my week" },
  });
  const create = screen.getByRole<HTMLButtonElement>("button", {
    name: "Create bot",
  });

  expect(await screen.findByText(claudeInstall)).toBeDefined();
  expect(screen.getByText(/sudo npm install -g/)).toBeDefined();
  expect(screen.getByText(opencodeInstall)).toBeDefined();
  expect(screen.getByText("Install an AI to create a bot.")).toBeDefined();
  expect(screen.queryByText(/^AI:/)).toBeNull();
  expect(create.disabled).toBe(true);

  held = ["claude-code"];
  fireEvent.click(screen.getAllByRole("button", { name: "Check again" })[0]!);

  expect(await screen.findByText("AI: Claude Code")).toBeDefined();
  expect(screen.queryByText(claudeInstall)).toBeNull();
});

const signedOut = async () => ({
  state: LoginState.LoginRead,
  detail: "",
  login: { harness: "claude-code", state: "missing", account: "" },
});

const workKey: Secret = {
  id: "work",
  name: "Work",
  kind: SecretKind.KindModel,
  provider: SecretProvider.ProviderAnthropic,
  allowedModels: ["claude-sonnet-5-5"],
  limits: { tokensPerDay: 0 },
  sites: [],
  uses: [],
  unread: false,
};

const written = () => {
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Loa" } });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Plans my week" },
  });
  return screen.getByRole<HTMLButtonElement>("button", { name: "Create bot" });
};

test("makes a bot on a chosen key with no sign-in, and gives it the key", async () => {
  const createBot = vi.fn<Core["createBot"]>(
    async () => ({ id: "loa" }) as never,
  );
  const giveSecret = vi
    .fn<Core["giveSecret"]>()
    .mockRejectedValueOnce(new Error("no keyring"));
  const created = vi.fn();
  render(
    <NewBotCard
      core={stubCore({
        login: signedOut,
        secrets: async () => [workKey],
        createBot,
        giveSecret,
      })}
      created={created}
      openAccounts={openAccounts}
    />,
  );
  chooseRole();
  const picker = await screen.findByRole("combobox", { name: "Model key" });
  const create = written();
  await waitFor(() => expect(create.disabled).toBe(true));

  fireEvent.change(picker, { target: { value: "work" } });
  fireEvent.click(screen.getByRole("combobox", { name: "Model" }));
  fireEvent.click(screen.getByRole("option", { name: /Sonnet 5.5/ }));
  expect(create.disabled).toBe(false);
  await act(async () => fireEvent.click(create));

  // The bot stands without its key: the card stays and says so.
  expect(screen.getByRole("alert").textContent).toContain("no keyring");
  expect(created).not.toHaveBeenCalled();

  await act(async () => fireEvent.click(create));

  expect(createBot).toHaveBeenCalledOnce();
  expect(giveSecret.mock.calls).toEqual([
    ["work", "loa"],
    ["work", "loa"],
  ]);
  expect(created).toHaveBeenCalledOnce();
});

test("makes a bot on the one model its key allows, with none to pick", async () => {
  const createBot = vi.fn<Core["createBot"]>(
    async () => ({ id: "loa" }) as never,
  );
  render(
    <NewBotCard
      core={stubCore({
        login: signedOut,
        secrets: async () => [workKey],
        createBot,
      })}
      created={() => {}}
      openAccounts={openAccounts}
    />,
  );
  chooseRole();
  const picker = await screen.findByRole("combobox", { name: "Model key" });
  const create = written();

  fireEvent.change(picker, { target: { value: "work" } });
  await act(async () => fireEvent.click(create));

  expect(createBot.mock.calls[0]?.[0].model).toBe("claude-sonnet-5-5");
});

// A card whose bot was made and whose key was answered with a failure,
// the key being kept for the bot or not.
const unkeyedCard = async (kept: boolean) => {
  const held: Secret = {
    ...workKey,
    uses: [{ bot: "loa", usage: null, spent: false }],
  };
  let made = false;
  const createBot = vi.fn<Core["createBot"]>(async () => {
    made = true;
    return { id: "loa" } as never;
  });
  const takeBackSecret = vi.fn<Core["takeBackSecret"]>(async () => {});
  const giveSecret = vi
    .fn<Core["giveSecret"]>()
    .mockRejectedValueOnce(new Error("no keyring"));
  const created = vi.fn();
  render(
    <NewBotCard
      core={stubCore({
        login: signedOut,
        secrets: async () => [
          made && kept ? held : workKey,
          { ...workKey, id: "other", name: "Other", allowedModels: ["x"] },
        ],
        createBot,
        giveSecret,
        takeBackSecret,
      })}
      created={created}
      openAccounts={openAccounts}
    />,
  );
  chooseRole();
  const picker = await screen.findByRole("combobox", { name: "Model key" });
  const create = written();
  fireEvent.change(picker, { target: { value: "work" } });
  fireEvent.click(screen.getByRole("combobox", { name: "Model" }));
  fireEvent.click(screen.getByRole("option", { name: /Sonnet 5.5/ }));
  await act(async () => fireEvent.click(create));
  return { picker, create, createBot, takeBackSecret, created };
};

test("takes back a key that was kept when the account is chosen for the bot made", async () => {
  const card = await unkeyedCard(true);

  fireEvent.change(card.picker, { target: { value: "" } });
  await act(async () => fireEvent.click(card.create));

  expect(card.takeBackSecret.mock.calls).toEqual([["work", "loa"]]);
  expect(card.createBot).toHaveBeenCalledOnce();
  expect(card.created).toHaveBeenCalledOnce();
});

test("locks all but the key once the bot is made", async () => {
  const card = await unkeyedCard(false);
  const locked = (element: HTMLElement) => element.matches(":disabled");

  expect(locked(screen.getByLabelText("Name"))).toBe(true);
  expect(locked(screen.getByLabelText("Instructions"))).toBe(true);
  expect(locked(screen.getByRole("combobox", { name: "Model" }))).toBe(true);
  expect(locked(card.picker)).toBe(false);
  // A key that does not allow the model the bot has is not offered.
  expect(
    [...(card.picker as HTMLSelectElement).options].map((o) => o.value),
  ).not.toContain("other");
  fireEvent.click(screen.getByRole("button", { name: "More settings" }));
  expect(locked(screen.getByLabelText("Engine"))).toBe(true);
});

test("leads someone signed out with no key to where one is made", async () => {
  const connectors = vi.fn();
  render(
    <ConnectorsOpener.Provider value={connectors}>
      <NewBotCard
        core={stubCore({ login: signedOut })}
        created={() => {}}
        openAccounts={openAccounts}
      />
    </ConnectorsOpener.Provider>,
  );
  chooseRole();

  fireEvent.click(
    await screen.findByRole("button", { name: "Add a model key" }),
  );

  expect(connectors).toHaveBeenCalledOnce();
});

test("fetches the engine of a Mac from the card and then can make the bot", async () => {
  let installed = false;
  codexCard(
    stubCore({
      engines: async () =>
        catalog.slice(0, 1).map((each) => ({
          ...each,
          fetched: true,
          installed,
        })),
      engineFetches: async () => [
        {
          harness: "claude-code",
          installed,
          size: 200_000_000,
          fetching: false,
          done: 0,
          failure: "",
          maker: "Anthropic",
          license: "Their terms",
          terms: "https://example.com/terms",
        },
      ],
      fetchEngine: async () => {
        installed = true;
      },
    }),
  );
  await screen.findByText("Download an AI for your bot to use.");

  fireEvent.click(await screen.findByRole("button", { name: "Download" }));

  await screen.findByText("AI: Claude Code", undefined, { timeout: 3000 });
  expect(screen.queryByRole("button", { name: "Download" })).toBeNull();
});
