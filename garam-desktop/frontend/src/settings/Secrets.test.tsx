import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import {
  Kind,
  type NewSecret,
  type OrgKeys,
  type Secret,
  type SecretChange,
  SecretKind,
  SecretProvider,
  SecretState,
} from "../core/hub";
import { Secrets } from "./Secrets";
import { loginPlaceOf, placeOf } from "./secretPlace";
import { clock, dayLimitEnds } from "../bots/state";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import {
  registrationOf,
  stubRegisteredBots,
} from "../testing/stubRegisteredBots";
import { stubWorkspace, WorkspaceKind } from "../bots/workspaceKind";

// Stands for the second kind of workspace a microVM brings back (#3007).
const MICROVM = "microvm" as WorkspaceKind;

afterEach(cleanup);

const PEOPLE = [
  { id: "ada", kind: Kind.KindBot, name: "Ada", role: "", look: "" },
  { id: "bo", kind: Kind.KindBot, name: "Bo", role: "", look: "" },
  { id: "me", kind: Kind.KindPerson, name: "Me", role: "", look: "" },
];

const STRIPE: Secret = {
  id: "stripe",
  name: "Stripe",
  kind: SecretKind.KindHTTP,
  allowedModels: [],
  limits: { tokensPerDay: 0 },
  sites: ["api.stripe.com", "*.stripe.com"],
  uses: [
    { bot: "ada", usage: null, spent: false },
    { bot: "bo", usage: null, spent: false },
  ],
  unread: false,
};

const done = { state: SecretState.SecretDone, detail: "" };

const type = (form: HTMLElement, label: string, value: string) =>
  fireEvent.change(within(form).getByLabelText(label), { target: { value } });

const press = (inside: HTMLElement, name: string) =>
  fireEvent.click(within(inside).getByRole("button", { name }));

const fill = async () => {
  fireEvent.click(await screen.findByRole("button", { name: "New secret" }));
  const form = screen.getByRole("form", { name: "New secret" });
  fireEvent.change(within(form).getByLabelText("Kind"), {
    target: { value: SecretKind.KindHTTP },
  });
  type(form, "Name", "Stripe");
  type(form, "Value", "fake-test-value-not-a-key");
  type(form, "Allowed sites", "api.stripe.com, *.stripe.com\n");
  return form;
};

test("lists each secret's sites and bots, each kept outside the bot", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        secrets: async () => [STRIPE],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Stripe" });
  const sites = within(card).getByRole("list", { name: "Allowed sites" });
  expect([...sites.children].map((site) => site.textContent)).toEqual([
    "api.stripe.com",
    "*.stripe.com",
  ]);
  const bots = within(card).getByRole("list", { name: "Bots given it" });
  await within(bots).findByText("Ada");
  expect([...bots.children].map((bot) => bot.textContent)).toEqual([
    "AdaKept outside the botTake back",
    "BoKept outside the botTake back",
  ]);
});

test("adds a secret, and shows its value nowhere after", async () => {
  let kept: Secret[] = [];
  const addSecret = vi.fn(async ({ name, sites }: NewSecret) => {
    kept = [{ ...STRIPE, name, sites, uses: [] }];
    return { ...done, secret: kept[0] };
  });
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => kept,
        addSecret,
      }}
    />,
  );

  const form = await fill();
  expect(within(form).getByLabelText("Value").getAttribute("type")).toBe(
    "password",
  );
  press(form, "Add secret");

  await screen.findByRole("article", { name: "Stripe" });
  expect(addSecret).toHaveBeenCalledWith({
    name: "Stripe",
    value: "fake-test-value-not-a-key",
    kind: SecretKind.KindHTTP,
    provider: undefined,
    allowedModels: [],
    limits: { tokensPerDay: 0 },
    sites: ["api.stripe.com", "*.stripe.com"],
  });
  expect(screen.queryByRole("form", { name: "New secret" })).toBeNull();
  expect(document.body.innerHTML).not.toContain("fake-test-value-not-a-key");

  // A form opened again holds nothing of the last one.
  fireEvent.click(screen.getByRole("button", { name: "New secret" }));
  expect(screen.getByLabelText<HTMLInputElement>("Value").value).toBe("");
});

test("adds no secret without a name, a value and a site", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
      }}
    />,
  );

  const form = await fill();
  const add = within(form).getByRole<HTMLButtonElement>("button", {
    name: "Add secret",
  });
  expect(add.disabled).toBe(false);
  for (const [label, filled] of [
    ["Name", "Stripe"],
    ["Value", "fake-test-value-not-a-key"],
    ["Allowed sites", "api.stripe.com"],
  ]) {
    type(form, label, "");
    expect(add.disabled).toBe(true);
    type(form, label, filled);
  }
});

test.each([
  [SecretState.SecretNoKeyring, /has no keyring/],
  [SecretState.SecretKeyringLocked, /keyring is locked/],
  [SecretState.SecretKeyringRefused, /keyring refused: it said no/],
])("says what to do where the keyring answers %s", async (state, words) => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        addSecret: async () => ({ state, detail: "it said no" }),
      }}
    />,
  );

  const form = await fill();
  press(form, "Add secret");

  expect((await within(form).findByRole("alert")).textContent).toMatch(words);
});

test("says why the core refused a secret", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        addSecret: async () => {
          throw new Error("a site is a host name");
        },
      }}
    />,
  );

  const form = await fill();
  press(form, "Add secret");

  expect((await within(form).findByRole("alert")).textContent).toBe(
    "Couldn’t add the secret: a site is a host name",
  );
});

test("changes the allowed sites and keeps the value", async () => {
  let kept = STRIPE;
  const changeSecret = vi.fn(async (_: string, change: SecretChange) => {
    kept = { ...kept, sites: change.sites };
    return { ...done, secret: kept };
  });
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => [kept],
        changeSecret,
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Stripe" });
  press(card, "Edit sites");
  const form = within(card).getByRole("form", { name: "Change allowed sites" });
  expect(
    within(form).getByLabelText<HTMLTextAreaElement>("Allowed sites").value,
  ).toBe("api.stripe.com\n*.stripe.com");
  type(form, "Allowed sites", "files.stripe.com:8443");
  press(form, "Save");

  await within(card).findByText("files.stripe.com:8443");
  expect(changeSecret).toHaveBeenCalledWith("stripe", {
    name: "Stripe",
    value: "",
    sites: ["files.stripe.com:8443"],
    allowedModels: [],
    limits: { tokensPerDay: 0 },
  });
});

test("removes a secret once the owner says so again", async () => {
  let kept = [STRIPE];
  const removeSecret = vi.fn(async () => {
    kept = [];
    return done;
  });
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => kept,
        removeSecret,
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Stripe" });
  press(card, "Remove");
  press(card, "Keep it");
  expect(removeSecret).not.toHaveBeenCalled();

  press(card, "Remove");
  press(card, "Remove Stripe");

  await screen.findByText("No secrets yet.");
  expect(removeSecret).toHaveBeenCalledWith("stripe");
});

test("keeps a secret the locked keyring did not remove", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => [STRIPE],
        removeSecret: async () => ({
          state: SecretState.SecretKeyringLocked,
          detail: "",
        }),
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Stripe" });
  press(card, "Remove");
  press(card, "Remove Stripe");

  expect((await within(card).findByRole("alert")).textContent).toMatch(
    /keyring is locked/,
  );
});

const LABELS = /Kept outside the bot|Inside the isolated bot|On this PC as is/;

const CLAUDE_KEY: Secret = {
  id: "claude",
  name: "Claude key",
  kind: SecretKind.KindModel,
  provider: SecretProvider.ProviderAnthropic,
  allowedModels: ["claude-sonnet-5-5"],
  limits: { tokensPerDay: 3000 },
  sites: ["api.anthropic.com"],
  uses: [{ bot: "ada", usage: [], spent: false }],
  unread: false,
};

test("keeps a model key and an HTTP secret outside the bot, and gives another secret no place", () => {
  expect(placeOf(SecretKind.KindModel)).toBe("outside");
  expect(placeOf(SecretKind.KindHTTP)).toBe("outside");
  expect(placeOf(SecretKind.KindOther)).toBeUndefined();
  expect(loginPlaceOf(undefined)).toBeUndefined();
  expect(loginPlaceOf(MICROVM)).toBe("inside");
  expect(loginPlaceOf(WorkspaceKind.KindHostSandbox)).toBe("pc");
});

test("labels each use as kept outside the bot wherever it works, and explains the label on a click", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => [
          { ...PEOPLE[0], workspaceKind: MICROVM },
          PEOPLE[1],
        ],
        secrets: async () => [
          CLAUDE_KEY,
          { ...STRIPE, uses: [STRIPE.uses![1]] },
        ],
      }}
    />,
  );

  const key = await screen.findByRole("article", { name: "Claude key" });
  const label = await within(key).findByRole("button", {
    name: "Kept outside the bot",
  });
  expect(within(key).queryByRole("note")).toBeNull();
  // No bot here runs on a harness that cannot take a model key.
  expect(within(key).queryByText(/cannot be given a model key/)).toBeNull();
  fireEvent.click(label);
  expect(within(key).getByRole("note").textContent).toMatch(
    /stand-in value.*tricked cannot send it out/,
  );

  const stripe = screen.getByRole("article", { name: "Stripe" });
  await within(stripe).findByRole("button", { name: "Kept outside the bot" });
  expect(within(stripe).queryByText("On this PC as is")).toBeNull();
});

test("says no bot can use a secret of another kind, and gives it no place", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        secrets: async () => [
          { ...CLAUDE_KEY, kind: SecretKind.KindOther, provider: undefined },
        ],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  expect(within(card).getByRole("note").textContent).toMatch(
    /No bot can use a secret of this kind/,
  );
  await within(card).findByText("Ada");
  expect(within(card).queryByRole("button", { name: LABELS })).toBeNull();
});

test("shows where each Claude bot's login lives, and no value", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => [
          { ...PEOPLE[0], workspaceKind: MICROVM },
          PEOPLE[1],
          { ...PEOPLE[2], harness: "other-engine" },
          { ...PEOPLE[2], id: "cy", name: "Cy", harness: "other-engine" },
        ],
      }}
    />,
  );

  const login = await screen.findByRole("region", { name: "Claude login" });
  const rows = await within(login).findAllByRole("listitem");
  expect(rows.map((row) => row.textContent)).toEqual([
    // A container bot signs in inside its own workspace (bot ADR 0077
    // decision 5), not on the PC.
    "AdaInside the isolated bot",
    "BoOn this PC as is",
  ]);
});

test("says on a model key which bots cannot be given one", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => [
          { ...PEOPLE[0], harness: "antigravity" },
          PEOPLE[1],
        ],
        secrets: async () => [
          { ...CLAUDE_KEY, uses: [] },
          { ...STRIPE, uses: [] },
        ],
      }}
    />,
  );

  const key = await screen.findByRole("article", { name: "Claude key" });
  const note = await within(key).findByText(/cannot be given a model key/);
  expect(note.textContent).toMatch(
    /Antigravity signs in with a Google login alone.*Ada cannot be given a model key/,
  );

  // A secret that is not a model key says nothing of it.
  const stripe = screen.getByRole("article", { name: "Stripe" });
  expect(within(stripe).queryByText(/cannot be given a model key/)).toBeNull();
});

test("adds a model key with its provider, allowed models and limit", async () => {
  const addSecret = vi.fn(async (_: NewSecret) => done);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => [],
        addSecret,
      }}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "New secret" }));
  const form = screen.getByRole("form", { name: "New secret" });
  expect(within(form).getByLabelText("Kind")).toHaveProperty(
    "value",
    SecretKind.KindModel,
  );
  type(form, "Name", "Claude key");
  type(form, "Value", "fake-test-value-not-a-key");
  fireEvent.change(within(form).getByLabelText("Provider"), {
    target: { value: SecretProvider.ProviderOpenAI },
  });
  type(form, "Allowed models (one per line, at least one)", "a\n\n b \n");
  expect(within(form).queryByLabelText(/per minute/)).toBeNull();
  type(form, "Tokens per day (none for no limit)", "3000");
  expect(within(form).queryByLabelText("Allowed sites")).toBeNull();
  press(form, "Add secret");

  await vi.waitFor(() => expect(addSecret).toHaveBeenCalled());
  expect(addSecret).toHaveBeenCalledWith({
    name: "Claude key",
    value: "fake-test-value-not-a-key",
    kind: SecretKind.KindModel,
    provider: SecretProvider.ProviderOpenAI,
    allowedModels: ["a", "b"],
    limits: { tokensPerDay: 3000 },
    sites: [],
  });
});

test("offers no secret of another kind, and refuses a limit that is no count", async () => {
  const addSecret = vi.fn(async (_: NewSecret) => done);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => [],
        addSecret,
      }}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "New secret" }));
  const form = screen.getByRole("form", { name: "New secret" });
  const kinds = within(form).getByLabelText<HTMLSelectElement>("Kind");
  expect([...kinds.options].map((option) => option.value)).toEqual([
    SecretKind.KindModel,
    SecretKind.KindHTTP,
  ]);
  type(form, "Name", "Audit hook");
  type(form, "Value", "fake-test-value-not-a-key");
  const add = within(form).getByRole<HTMLButtonElement>("button", {
    name: "Add secret",
  });
  type(form, "Tokens per day (none for no limit)", "many");
  expect(add.disabled).toBe(true);
  fireEvent.change(kinds, { target: { value: SecretKind.KindHTTP } });
  type(form, "Allowed sites", "audit.example.com");
  expect(add.disabled).toBe(false);
  press(form, "Add secret");

  await vi.waitFor(() => expect(addSecret).toHaveBeenCalled());
  expect(addSecret).toHaveBeenCalledWith({
    name: "Audit hook",
    value: "fake-test-value-not-a-key",
    kind: SecretKind.KindHTTP,
    provider: undefined,
    allowedModels: [],
    limits: { tokensPerDay: 0 },
    sites: ["audit.example.com"],
  });
});

test("changes a model key's models and limit and keeps its value", async () => {
  const changeSecret = vi.fn(async (_: string, __: SecretChange) => done);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => [CLAUDE_KEY],
        changeSecret,
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  expect(
    within(card).getByRole("list", { name: "Allowed models" }).textContent,
  ).toBe("Claude Sonnet 5.5");
  expect(
    within(card).getByText(
      `3000 tokens per day, counted anew at ${clock(
        dayLimitEnds(),
        (at, options) =>
          new Date(at).toLocaleTimeString("en-US", {
            ...options,
            hour: "2-digit",
            hourCycle: "h23",
          }),
      )}`,
    ),
  ).toBeTruthy();
  expect(within(card).queryByRole("button", { name: "Edit sites" })).toBeNull();
  press(card, "Edit models and limit");
  const form = within(card).getByRole("form", {
    name: "Change models and limit",
  });
  const tick = (name: string) =>
    fireEvent.click(within(form).getByRole("checkbox", { name }));
  tick("Claude Opus 5.5");
  tick("Claude Sonnet 5.5");
  type(form, "Tokens per day (none for no limit)", "5000");
  press(form, "Save");

  await vi.waitFor(() => expect(changeSecret).toHaveBeenCalled());
  expect(changeSecret).toHaveBeenCalledWith("claude", {
    name: "Claude key",
    value: "",
    sites: ["api.anthropic.com"],
    allowedModels: ["claude-opus-5-5"],
    limits: { tokensPerDay: 5000 },
  });
});

test("shows no login place until the PC's default is known", async () => {
  let answer: (kind: WorkspaceKind) => void = () => {};
  const core = {
    ...stubHub,
    ...stubWorkspace,
    ...stubOrganization,
    ...stubRegisteredBots,
    workspaceDefault: () => new Promise<WorkspaceKind>((r) => (answer = r)),
    participants: async () => [PEOPLE[0]],
  };
  render(<Secrets core={core} />);

  const login = await screen.findByRole("region", { name: "Claude login" });
  await within(login).findByText("Ada");
  expect(within(login).queryByRole("button", { name: LABELS })).toBeNull();

  answer(MICROVM);
  await within(login).findByRole("button", { name: "Inside the isolated bot" });
});

test("shows each bot's model usage of a model key as information, and nothing where none arrived", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        secrets: async () => [
          {
            ...CLAUDE_KEY,
            uses: [
              {
                bot: "ada",
                usage: [
                  {
                    model: "claude-sonnet-5-5",
                    requests: 1200,
                    inputTokens: 34000,
                    outputTokens: 5600,
                    refused: 2,
                    unreadRequests: 0,
                    since: "2026-12-01T09:00:00Z",
                  },
                  {
                    model: "gpt-6",
                    requests: 3,
                    inputTokens: 10,
                    outputTokens: 5,
                    refused: 0,
                    unreadRequests: 2,
                    since: "2026-12-01T09:00:00Z",
                  },
                ],
                spent: true,
              },
              {
                bot: "bo",
                usage: [],
                spent: false,
              },
            ],
          },
        ],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  const ada = await within(card).findByRole("list", {
    name: "Ada’s model usage",
  });
  expect(ada.textContent).toMatch(
    /claude-sonnet-5-5 1,200 requests, 34,000 tokens in, 5,600 tokens out, 2 refused, since /,
  );
  const missing = /the usage of 2 requests could not be read/;
  expect(
    within(ada)
      .getAllByRole("listitem")
      .map((line) => missing.test(line.textContent ?? "")),
  ).toEqual([false, true]);
  expect(within(card).getAllByText("Today’s limit is used up")).toHaveLength(1);
  expect(within(card).queryByRole("status")).toBeNull();
  expect(
    within(card).queryByRole("list", { name: "Bo’s model usage" }),
  ).toBeNull();
  expect(within(card).getByText(/never counts toward a plan/)).toBeTruthy();
});

test("says that a limit may not hold where the use could not be read", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        secrets: async () => [{ ...CLAUDE_KEY, unread: true }],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  expect(within(card).getByRole("status").textContent).toBe(
    "What the bots used could not be read, so today’s limit may not hold.",
  );
});

test("shows no usage note where no bot's usage arrived", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        secrets: async () => [CLAUDE_KEY],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  await within(card).findByText("Ada");
  expect(within(card).queryByText(/never counts toward a plan/)).toBeNull();
});

const BASE_URL: Secret = {
  ...STRIPE,
  id: "base",
  name: "Base URL",
  uses: [{ bot: "bo", usage: null, spent: false }],
};

test("takes back a use, and says why where the core would not", async () => {
  const takeBackSecret = vi
    .fn<(id: string, bot: string) => Promise<void>>()
    .mockRejectedValueOnce(new Error("the keyring is locked"))
    .mockResolvedValueOnce(undefined);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        secrets: async () => [BASE_URL],
        takeBackSecret,
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Base URL" });
  await within(card).findByRole("button", {
    name: "Take Base URL back from Bo",
  });
  press(card, "Take Base URL back from Bo");
  expect((await within(card).findByRole("alert")).textContent).toContain(
    "the keyring is locked",
  );

  press(card, "Take Base URL back from Bo");
  await vi.waitFor(() => expect(takeBackSecret).toHaveBeenCalledTimes(2));
  expect(takeBackSecret).toHaveBeenCalledWith("base", "bo");
  await vi.waitFor(() => expect(within(card).queryByRole("alert")).toBeNull());
});

const ORG_KEYS: OrgKeys[] = [
  {
    org: "acme",
    orgName: "Acme",
    keys: [
      {
        name: "claude-team",
        provider: "anthropic",
        cluster: "seoul-1",
        allowedModels: ["claude-sonnet-5-5"],
        ready: "True",
        reason: "Accepted",
        message: "",
      },
      {
        name: "gpt-team",
        provider: "openai",
        cluster: "seoul-1",
        allowedModels: ["gpt-5"],
        ready: "False",
        reason: "KeyMissing",
        message: "no Secret openai-key",
      },
    ],
  },
  { org: "beta", orgName: "Beta", keys: null, failure: "unreachable" },
];

test("lists each organization's keys by name with why one cannot be used, and takes no value", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        orgKeys: async () => ORG_KEYS,
      }}
    />,
  );

  const section = await screen.findByRole("region", {
    name: "Organization keys",
  });
  const acme = within(section).getByRole("list", { name: "Acme’s keys" });
  expect([...acme.children].map((key) => key.textContent)).toEqual([
    "claude-teamanthropic on seoul-1",
    "gpt-teamopenai on seoul-1The cluster holds no key for it: no Secret openai-key",
  ]);
  expect(within(section).getByRole("alert").textContent).toContain(
    "unreachable",
  );
  expect(within(section).queryByRole("textbox")).toBeNull();
  expect(within(section).queryByRole("button")).toBeNull();
});

test("shows no organization keys while the owner is in no organization", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
      }}
    />,
  );

  await screen.findByText("No secrets yet.");
  expect(
    screen.queryByRole("region", { name: "Organization keys" }),
  ).toBeNull();
});

const modelKeyed = (
  id: string,
  provider: SecretProvider,
  ...bots: string[]
): Secret => ({
  ...STRIPE,
  id,
  name: id,
  kind: SecretKind.KindModel,
  provider,
  sites: [],
  uses: bots.map((bot) => ({ bot, usage: null, spent: false })),
});

const giving = (secrets: Secret[], over: Partial<typeof stubHub> = {}) =>
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        ...stubOrganization,
        ...stubRegisteredBots,
        participants: async () => PEOPLE,
        secrets: async () => secrets,
        ...over,
      }}
    />,
  );

test("gives a secret to a bot that was not given it, and to no other", async () => {
  const giveSecret = vi.fn(async () => {});
  giving([{ ...STRIPE, uses: [STRIPE.uses![0]!] }], { giveSecret });

  const card = await screen.findByRole("article", { name: "Stripe" });
  press(card, "Give Stripe to a bot");
  const form = within(card).getByRole("form", { name: "Give Stripe to a bot" });
  expect(
    within(form)
      .getAllByRole("option")
      .map((option) => option.textContent),
  ).toEqual(["Bo"]);
  expect(giveSecret).not.toHaveBeenCalled();
  await act(async () => press(form, "Give"));

  expect(giveSecret).toHaveBeenCalledExactlyOnceWith("stripe", "bo");
});

test("offers no giving of a secret no route reaches a bot with, or every bot holds", async () => {
  giving(
    [STRIPE, { ...STRIPE, id: "o", name: "Old", uses: [] }].map((each) =>
      each.id === "o" ? { ...each, kind: SecretKind.KindOther } : each,
    ),
  );

  await screen.findByRole("article", { name: "Old" });
  await screen.findAllByText("Ada");
  expect(screen.queryByRole("button", { name: /to a bot/ })).toBeNull();
});

test("gives a bot the new model key before it takes its old one back", async () => {
  const calls: string[] = [];
  giving(
    [
      modelKeyed("Old key", SecretProvider.ProviderAnthropic, "ada"),
      modelKeyed("New key", SecretProvider.ProviderAnthropic, "bo"),
    ],
    {
      giveSecret: async (id, bot) => void calls.push(`give ${id} ${bot}`),
      takeBackSecret: async (id, bot) => void calls.push(`take ${id} ${bot}`),
    },
  );

  const card = await screen.findByRole("article", { name: "New key" });
  press(card, "Give New key to a bot");
  await act(async () => press(card, "Give"));

  expect(calls).toEqual(["give New key ada", "take Old key ada"]);
});

const openGiving = async (name: string) => {
  const card = await screen.findByRole("article", { name });
  press(card, `Give ${name} to a bot`);
  return within(card).getByRole("form", { name: `Give ${name} to a bot` });
};

const optionsOf = (form: HTMLElement) =>
  within(form)
    .getAllByRole("option")
    .map((option) => option.textContent);

test("says before a key is given that the bot is charged on it, and in whose place", async () => {
  giving([
    modelKeyed("Old key", SecretProvider.ProviderAnthropic, "ada"),
    modelKeyed("New key", SecretProvider.ProviderAnthropic),
  ]);

  const form = await openGiving("New key");
  expect(form.textContent).toContain(
    "Ada will use this key in place of Old key. You are charged",
  );

  fireEvent.change(within(form).getByLabelText("Bot"), {
    target: { value: "bo" },
  });
  expect(form.textContent).toContain(
    "Bo will use this key from now on. You are charged",
  );
});

test("says nothing of charges when a secret that is no model key is given", async () => {
  giving([{ ...STRIPE, uses: [] }]);

  const form = await openGiving("Stripe");

  expect(form.textContent).not.toContain("charged");
});

test("tells bots of one name apart by their organization, else their role", async () => {
  giving(
    [
      { ...STRIPE, uses: [] },
      modelKeyed("Key", SecretProvider.ProviderAnthropic),
    ],
    {
      participants: async () => [
        { ...PEOPLE[0]!, role: "Planner" },
        { ...PEOPLE[1]!, name: "Ada" },
        { ...PEOPLE[1]!, id: "cy", name: "Cy" },
        { ...PEOPLE[1]!, id: "di", name: "Di" },
        { ...PEOPLE[1]!, id: "di2", name: "Di" },
      ],
    },
  );

  const form = await openGiving("Key");

  await vi.waitFor(() =>
    expect(optionsOf(form)).toEqual([
      "Ada · Planner",
      "Ada · bo",
      "Cy",
      "Di · di",
      "Di · di2",
    ]),
  );
});

test("offers no model key to a bot with its own workspace", async () => {
  giving([modelKeyed("Key", SecretProvider.ProviderAnthropic)], {
    participants: async () => [
      PEOPLE[0]!,
      { ...PEOPLE[1]!, workspaceKind: MICROVM },
    ],
  });

  const form = await openGiving("Key");

  expect(optionsOf(form)).toEqual(["Ada"]);
});

test("offers no HTTP secret to a bot of an organization", async () => {
  giving([{ ...STRIPE, uses: [] }], {
    registrations: async () => [registrationOf({ bot: "bo" })],
  } as never);

  const form = await openGiving("Stripe");

  expect(optionsOf(form)).toEqual(["Ada"]);
});
