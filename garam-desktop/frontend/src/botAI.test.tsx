import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { type BotAI, toldAt, useAIWords } from "./botAI";
import { BotList } from "./BotList";
import { ClusterProfile } from "./BotProfile";
import { LanguageProvider } from "./i18n";
import type { Bot, Core } from "./place";
import { type Registration, RegistrationState } from "./registeredBots";
import { stubCore } from "./stubCore";
import { registrationOf } from "./stubRegisteredBots";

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
    "a model of the catalog by its name",
    { engine: "claude-code", model: "claude-opus-5-5" },
    "Anthropic · Opus 5.5",
  ],
  [
    "the engine's own where none is set",
    { engine: "codex", model: "" },
    "OpenAI · Codex’s own",
  ],
  [
    "a model the catalog lacks as it is",
    { engine: "claude-code", model: "claude-next" },
    "Anthropic · claude-next",
  ],
  [
    "the company garam answered before the catalog's",
    { engine: "claude-code", company: "Example", model: "x" },
    "Example · x",
  ],
  [
    "no company for an engine that runs any company's models",
    { engine: "opencode", model: "someone/model" },
    "opencode (company not known) · someone/model",
  ],
  [
    "no company for an engine the catalog lacks",
    { engine: "gravity" },
    "gravity (company not known) · gravity’s own",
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
  await said("claude-code (company not known) · claude-code’s own");
});

test("says no company as not known before the catalog answered", () => {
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

test("the time told is that of the AI the bot runs on now, of a registration that stands", () => {
  expect(toldAt(scout, [told()])).toBe("2026-12-23T09:00:00Z");
  expect(toldAt({ ...scout, model: "" }, [told()])).toBeUndefined();
  expect(toldAt({ ...scout, harness: "codex" }, [told()])).toBeUndefined();
  expect(
    toldAt(scout, [told({ state: RegistrationState.StateEnded })]),
  ).toBeUndefined();
  expect(toldAt(scout, [told({ bot: "other" })])).toBeUndefined();
  expect(
    toldAt({ name: "scout", harness: "", model: "" }, [
      registrationOf({ bot: "scout", state: RegistrationState.StateActive }),
    ]),
  ).toBeUndefined();
});

const korean = (registrations: Registration[]) =>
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
        core={stubCore({ registrations: async () => registrations })}
        bots={[
          { ...scout, activity: { finished: [] }, fault: "" } as unknown as Bot,
        ]}
        selected="scout"
        open={() => {}}
        newBot={() => {}}
        changed={() => {}}
        paused={() => {}}
        chat={() => {}}
      />
    </LanguageProvider>,
  );

test("a bot's profile says its AI, that this PC says so, and when the organization was told", async () => {
  korean([told()]);

  // Once in the list and once in the profile.
  expect(await screen.findAllByText("Anthropic · Opus 5.5")).toHaveLength(2);
  const source = await screen.findByText(/^이 PC가 알려 준 값 · .*에 알림$/);
  expect(source.textContent).toContain("2026");
});

test("a bot no organization was told of says only that this PC says so", async () => {
  korean([]);

  expect(await screen.findByText("이 PC가 알려 준 값")).toBeDefined();
});

test("the profile of a cluster's bot says the AI garam answered, and not that this PC says so", async () => {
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

  await said("OpenAI · Codex’s own");
  expect(screen.queryByText(/As the PC reports/)).toBeNull();
});
