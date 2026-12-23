import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type BotAI, tellingOf, useAIWords } from "./botAI";
import { BotList } from "./BotList";
import { ClusterProfile } from "./BotProfile";
import { LanguageProvider } from "./i18n";
import { OrgPeople } from "./OrgPeople";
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
    { engine: "claude-code", model: "claude-opus-5-5", declared: true },
    "Anthropic · Claude Opus 5.5",
  ],
  [
    "the engine's own where none is set",
    { engine: "codex", model: "", declared: true },
    "OpenAI · Codex’s own",
  ],
  [
    "a model the catalog lacks as it is",
    { engine: "claude-code", model: "claude-next", declared: true },
    "Anthropic · claude-next",
  ],
  [
    "the company garam answered before the catalog's",
    { engine: "claude-code", company: "Example", model: "x" },
    "Example · x",
  ],
  [
    "no company for an engine that runs any company's models",
    { engine: "opencode", model: "someone/model", declared: true },
    "opencode (company not known) · someone/model",
  ],
  [
    "no company for an engine the catalog lacks",
    { engine: "gravity", declared: true },
    "gravity (company not known) · gravity’s own",
  ],
  [
    "no company where garam answered none, though the catalog has one",
    { engine: "claude-code", model: "claude-opus-5-5" },
    "Claude Code (company not known) · Claude Opus 5.5",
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
  expect(tellingOf(scout, [told()])).toEqual({ at: "2026-12-23T09:00:00Z" });
  expect(tellingOf({ ...scout, model: "" }, [told()])).toEqual({});
  expect(tellingOf({ ...scout, harness: "codex" }, [told()])).toEqual({});
  expect(
    tellingOf(scout, [told({ state: RegistrationState.StateEnded })]),
  ).toBeUndefined();
  expect(tellingOf(scout, [told({ bot: "other" })])).toBeUndefined();
  expect(tellingOf({ ...scout, harness: "" }, [told()])).toBeUndefined();
});

const korean = (held: Registration[], registrations = async () => held) =>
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
  expect(
    await screen.findAllByText("Anthropic · Claude Opus 5.5"),
  ).toHaveLength(2);
  const source = await screen.findByText(/^PC가 알려 준 값 · .*에 알림$/);
  expect(source.textContent).toContain("2026");
});

test("a bot whose organization was not told of its AI yet says only that the PC reports it", async () => {
  korean([told({ ai: { engine: "", company: "", model: "" } })]);

  expect(await screen.findByText("PC가 알려 준 값")).toBeDefined();
});

test("a bot of no organization does not say that the PC reports its AI", async () => {
  const registrations = vi.fn(async (): Promise<Registration[]> => []);
  korean([], registrations);

  expect(
    await screen.findAllByText("Anthropic · Claude Opus 5.5"),
  ).toHaveLength(2);
  await waitFor(() => expect(registrations).toHaveBeenCalled());
  expect(screen.queryByText(/PC가 알려 준 값/)).toBeNull();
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
  await said("Anthropic · Claude Opus 5.5");
  fireEvent.click(await screen.findByRole("button", { name: /Cleo/ }));
  await said("Claude Code (company not known) · Claude Code’s own");
});
