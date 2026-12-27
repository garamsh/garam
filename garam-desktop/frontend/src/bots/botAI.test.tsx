import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type BotAI, useAIWords } from "./botAI";
import { BotList } from "./BotList";
import { ClusterProfile } from "./BotProfile";
import { LanguageProvider } from "../i18n";
import { OrgPeople } from "../orgs/OrgPeople";
import type { Bot, Core } from "../core/place";
import { type Registration, RegistrationState } from "../core/registeredBots";
import { stubCore } from "../testing/stubCore";
import { registrationOf } from "../testing/stubRegisteredBots";

afterEach(cleanup);

function Words({
  ai,
  core = stubCore(),
}: {
  ai?: BotAI;
  core?: Pick<Core, "engines">;
}) {
  return <p data-testid="ai">{useAIWords(core)(ai)}</p>;
}

const said = async (words: string) =>
  expect((await screen.findByText(words)).textContent).toBe(words);

test.each<[string, BotAI | undefined, string]>([
  [
    "a model of the catalog by its name, without its company",
    { engine: "claude-code", company: "Anthropic", model: "claude-opus-5-5" },
    "Claude Opus 5.5",
  ],
  [
    "the engine's own where no model is set",
    { engine: "codex", model: "" },
    "Codex’s own",
  ],
  [
    "a model the catalog lacks as it is",
    { engine: "claude-code", model: "claude-next" },
    "claude-next",
  ],
  [
    "the engine's own by its ID for an engine the catalog lacks",
    { engine: "gravity" },
    "gravity’s own",
  ],
  ["not known where nothing says it", undefined, "Not known"],
  ["not known where the engine is empty", { engine: "" }, "Not known"],
])("says %s", async (_, ai, words) => {
  render(<Words ai={ai} />);
  await said(words);
});

test("says the engine by its ID where the catalog could not be read", async () => {
  const core = {
    engines: async () => {
      throw new Error("no catalog");
    },
  };
  render(<Words ai={{ engine: "claude-code" }} core={core} />);
  await said("claude-code’s own");
});

test("says no engine by its ID before the catalog answered", () => {
  render(
    <Words
      ai={{ engine: "claude-code" }}
      core={{ engines: () => new Promise(() => {}) }}
    />,
  );
  expect(screen.getByTestId("ai").textContent).toBe("");
});

const scout = {
  name: "scout",
  harness: "claude-code",
  model: "claude-opus-5-5",
};
const told = (over: Partial<Registration> = {}) =>
  registrationOf({
    bot: "scout",
    state: RegistrationState.StateActive,
    ai: {
      engine: "claude-code",
      company: "Anthropic",
      model: "claude-opus-5-5",
    },
    aiToldAt: "2026-12-23T09:00:00Z",
    ...over,
  });

const korean = (
  held: Registration[],
  registrations = async () => held,
  selected?: string,
) =>
  render(
    <LanguageProvider
      core={
        {
          language: async () => "ko",
          setLanguage: async (kept: string) => kept,
        } as never
      }
    >
      <BotList
        core={stubCore({ registrations })}
        bots={[
          { ...scout, activity: { finished: [] }, fault: "" } as unknown as Bot,
        ]}
        selected={selected}
        open={() => {}}
        newBot={() => {}}
        changed={() => {}}
        paused={() => {}}
        chat={() => {}}
      />
    </LanguageProvider>,
  );

test("a bot's list and profile say its model alone, and not that this PC reports it", async () => {
  // Once in the list, and once on the bot's page.
  for (const selected of [undefined, "scout"]) {
    korean([told()], undefined, selected);

    expect(await screen.findAllByText("Claude Opus 5.5")).toHaveLength(1);
    expect(screen.queryByText(/Anthropic|PC가 알려/)).toBeNull();
    cleanup();
  }
});

test("the profile of a cluster's bot says the model garam answered, without its company", async () => {
  render(
    <ClusterProfile
      core={stubCore()}
      bot={{
        grn: "grn:acme/iam/bot/c",
        org: "acme",
        name: "Cleo",
        namespace: "team",
        instance: "grn:acme/iam/instance/9f",
        instanceName: "lab-1",
        ai: { engine: "codex", company: "OpenAI", model: "" },
      }}
      close={() => {}}
    />,
  );

  await said("Codex’s own");
});

test("an organization's People says which AI runs each bot, as garam answers it", async () => {
  render(
    <OrgPeople
      core={stubCore({
        registrations: async () => [
          told({ organization: "o1", name: "Painter" }),
        ],
        chatBots: async () => [
          {
            grn: "grn:o1/iam/bot/c",
            org: "o1",
            name: "Cleo",
            namespace: "team",
            instance: "grn:o1/iam/instance/9f",
            instanceName: "lab-1",
            ai: { engine: "claude-code", company: "", model: "" },
          },
        ],
      })}
      org={{
        id: "o1",
        name: "Acme",
        joinedAt: "2026-12-11T10:00:00Z",
        registered: [],
      }}
      role="member"
      admin={false}
      manage={() => {}}
      changed={() => {}}
      chat={() => {}}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: /Painter/ }));
  await said("Claude Opus 5.5");
  fireEvent.click(await screen.findByRole("button", { name: /Cleo/ }));
  await said("Claude Code’s own");
});

test.each([
  ["claude-code", true],
  ["codex", false],
])(
  "a cluster's bot on %s has a suggestion setting only where its engine suggests",
  async (engine, offered) => {
    const setSuggestions = vi.fn(async () => {});
    render(
      <ClusterProfile
        core={stubCore({ setSuggestions })}
        bot={{
          grn: "grn:acme/iam/bot/c",
          org: "acme",
          name: "Cleo",
          namespace: "team",
          instance: "grn:acme/iam/instance/9f",
          instanceName: "lab-1",
          ai: { engine, company: "", model: "" },
        }}
        close={() => {}}
      />,
    );

    const setting = () =>
      screen.queryByRole("switch", { name: "Suggest what to say next" });
    if (!offered) {
      await screen.findAllByText("Cleo");
      expect(setting()).toBeNull();
      return;
    }
    await waitFor(() =>
      expect(setting()?.getAttribute("aria-checked")).toBe("true"),
    );
    fireEvent.click(setting()!);
    expect(setSuggestions).toHaveBeenCalledWith("grn:acme/iam/bot/c", false);
  },
);

test("names the engine alone in a column headed AI, where no model is set", async () => {
  function Column() {
    return (
      <p data-testid="ai">
        {useAIWords(stubCore())({ engine: "codex", model: "" }, "column")}
      </p>
    );
  }
  render(<Column />);
  await said("Codex");
});
