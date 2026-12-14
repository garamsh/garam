import {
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
  type Secret,
  type SecretChange,
  SecretKind,
  SecretProvider,
  SecretState,
} from "./hub";
import { Secrets } from "./Secrets";
import { loginPlaceOf, placeOf } from "./secretPlace";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";
import { stubWorkspace, WorkspaceKind } from "./workspaceKind";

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
  limits: { requestsPerMinute: 0, tokensPerDay: 0 },
  sites: ["api.stripe.com", "*.stripe.com"],
  uses: [
    { bot: "ada", env: "", protected: true, refused: false, usage: null },
    {
      bot: "bo",
      env: "STRIPE_KEY",
      protected: false,
      refused: false,
      usage: null,
    },
  ],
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

test("lists each secret's sites and bots, and which use is not protected", async () => {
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
    "AdaOn this PC as isTurn on mvmd to isolate it",
    "BoOn this PC as isTurn on mvmd to isolate itSTRIPE_KEY",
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
    limits: { requestsPerMinute: 0, tokensPerDay: 0 },
    sites: ["api.stripe.com", "*.stripe.com"],
  });
  expect(screen.queryByRole("form", { name: "New secret" })).toBeNull();
  expect(document.body.innerHTML).not.toContain("fake-test-value-not-a-key");

  // A form opened again holds nothing of the last one.
  fireEvent.click(screen.getByRole("button", { name: "New secret" }));
  expect(screen.getByLabelText<HTMLInputElement>("Value").value).toBe("");
});

test("adds no secret without a name, a value and a site", async () => {
  render(<Secrets core={{ ...stubHub, ...stubWorkspace }} />);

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
    limits: { requestsPerMinute: 0, tokensPerDay: 0 },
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
  limits: { requestsPerMinute: 30, tokensPerDay: 0 },
  sites: ["api.anthropic.com"],
  uses: [{ bot: "ada", env: "", protected: true, refused: false, usage: [] }],
};

test("chooses where a secret lives from its kind and whether the bot is on mvmd", () => {
  expect(placeOf(SecretKind.KindModel, undefined)).toBeUndefined();
  expect(loginPlaceOf(undefined)).toBeUndefined();
  expect(placeOf(SecretKind.KindModel, true)).toBe("outside");
  expect(placeOf(SecretKind.KindHTTP, true)).toBe("outside");
  expect(placeOf(SecretKind.KindOther, true)).toBe("inside");
  for (const kind of [
    SecretKind.KindModel,
    SecretKind.KindHTTP,
    SecretKind.KindOther,
  ]) {
    expect(placeOf(kind, false)).toBe("pc");
  }
  expect(loginPlaceOf(true)).toBe("inside");
  expect(loginPlaceOf(false)).toBe("pc");
});

test("labels each use by the bot's own workspace, and explains the label on a click", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        participants: async () => [
          { ...PEOPLE[0], workspaceKind: WorkspaceKind.KindMvmd },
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
  fireEvent.click(label);
  expect(within(key).getByRole("note").textContent).toMatch(
    /stand-in value.*tricked cannot send it out/,
  );

  const stripe = screen.getByRole("article", { name: "Stripe" });
  expect(
    within(stripe).getByRole("button", { name: "On this PC as is" }),
  ).toBeTruthy();
  expect(within(stripe).getByText("Turn on mvmd to isolate it")).toBeTruthy();
});

test("a bot that follows an mvmd default is labelled as on mvmd", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        workspaceDefault: async () => WorkspaceKind.KindMvmd,
        participants: async () => PEOPLE,
        secrets: async () => [
          { ...CLAUDE_KEY, kind: SecretKind.KindOther, provider: undefined },
        ],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  await within(card).findByRole("button", { name: "Inside the isolated bot" });
});

test("shows where each Claude bot's login lives, and no value", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        participants: async () => [
          { ...PEOPLE[0], workspaceKind: WorkspaceKind.KindMvmd },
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
    "AdaInside the isolated bot",
    "BoOn this PC as isTurn on mvmd to isolate it",
  ]);
});

test("adds a model key with its provider, allowed models and limits", async () => {
  const addSecret = vi.fn(async (_: NewSecret) => done);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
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
  type(
    form,
    "Allowed models (one per line; none allows every model)",
    "a\n\n b \n",
  );
  type(form, "Requests per minute (none for no limit)", "30");
  expect(within(form).queryByLabelText("Allowed sites")).toBeNull();
  press(form, "Add secret");

  await vi.waitFor(() => expect(addSecret).toHaveBeenCalled());
  expect(addSecret).toHaveBeenCalledWith({
    name: "Claude key",
    value: "fake-test-value-not-a-key",
    kind: SecretKind.KindModel,
    provider: SecretProvider.ProviderOpenAI,
    allowedModels: ["a", "b"],
    limits: { requestsPerMinute: 30, tokensPerDay: 0 },
    sites: [],
  });
});

test("adds an other secret with no site, and refuses a limit that is no count", async () => {
  const addSecret = vi.fn(async (_: NewSecret) => done);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        secrets: async () => [],
        addSecret,
      }}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "New secret" }));
  const form = screen.getByRole("form", { name: "New secret" });
  type(form, "Name", "Database password");
  type(form, "Value", "fake-test-value-not-a-key");
  const add = within(form).getByRole<HTMLButtonElement>("button", {
    name: "Add secret",
  });
  type(form, "Tokens per day (none for no limit)", "many");
  expect(add.disabled).toBe(true);
  fireEvent.change(within(form).getByLabelText("Kind"), {
    target: { value: SecretKind.KindOther },
  });
  expect(add.disabled).toBe(false);
  press(form, "Add secret");

  await vi.waitFor(() => expect(addSecret).toHaveBeenCalled());
  expect(addSecret).toHaveBeenCalledWith({
    name: "Database password",
    value: "fake-test-value-not-a-key",
    kind: SecretKind.KindOther,
    provider: undefined,
    allowedModels: [],
    limits: { requestsPerMinute: 0, tokensPerDay: 0 },
    sites: [],
  });
});

test("changes a model key's models and limits and keeps its value", async () => {
  const changeSecret = vi.fn(async (_: string, __: SecretChange) => done);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        secrets: async () => [CLAUDE_KEY],
        changeSecret,
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  expect(
    within(card).getByRole("list", { name: "Allowed models" }).textContent,
  ).toBe("claude-sonnet-5-5");
  expect(within(card).getByText("30 requests per minute")).toBeTruthy();
  expect(
    within(card).getByText(/in normal mode they are not applied/),
  ).toBeTruthy();
  expect(within(card).queryByRole("button", { name: "Edit sites" })).toBeNull();
  press(card, "Edit models and limits");
  const form = within(card).getByRole("form", {
    name: "Change models and limits",
  });
  type(form, "Allowed models (one per line; none allows every model)", "");
  type(form, "Tokens per day (none for no limit)", "5000");
  press(form, "Save");

  await vi.waitFor(() => expect(changeSecret).toHaveBeenCalled());
  expect(changeSecret).toHaveBeenCalledWith("claude", {
    name: "Claude key",
    value: "",
    sites: ["api.anthropic.com"],
    allowedModels: [],
    limits: { requestsPerMinute: 30, tokensPerDay: 5000 },
  });
});

test("shows no label until the PC's default is known", async () => {
  let answer: (kind: WorkspaceKind) => void = () => {};
  const core = {
    ...stubHub,
    ...stubWorkspace,
    workspaceDefault: () => new Promise<WorkspaceKind>((r) => (answer = r)),
    participants: async () => PEOPLE,
    secrets: async () => [CLAUDE_KEY],
  };
  render(<Secrets core={core} />);

  const card = await screen.findByRole("article", { name: "Claude key" });
  await within(card).findByText("Ada");
  expect(within(card).queryByRole("button", { name: LABELS })).toBeNull();

  answer(WorkspaceKind.KindMvmd);
  await within(card).findByRole("button", { name: "Kept outside the bot" });
});

test("shows no label where the PC's default cannot be read", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        workspaceDefault: async () => {
          throw new Error("no answer");
        },
        participants: async () => PEOPLE,
        secrets: async () => [CLAUDE_KEY],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  await within(card).findByText("Ada");
  expect(within(card).queryByRole("button", { name: LABELS })).toBeNull();
});

test("shows each bot's model usage of a model key as information, and nothing where none arrived", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        participants: async () => PEOPLE,
        secrets: async () => [
          {
            ...CLAUDE_KEY,
            uses: [
              {
                bot: "ada",
                env: "",
                protected: true,
                refused: false,
                usage: [
                  {
                    model: "claude-sonnet-5-5",
                    requests: 1200,
                    inputTokens: 34000,
                    outputTokens: 5600,
                    refused: 2,
                    since: "2026-12-01T09:00:00Z",
                    limit: "tokensPerDay",
                    limitAt: "2026-12-14T10:00:00Z",
                  },
                ],
              },
              {
                bot: "bo",
                env: "",
                protected: true,
                refused: false,
                usage: [],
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
    /claude-sonnet-5-5 1,200 requests, 34,000 tokens in, 5,600 tokens out, 2 refused, since .*reached its tokens per day limit at/,
  );
  expect(
    within(card).queryByRole("list", { name: "Bo’s model usage" }),
  ).toBeNull();
  expect(within(card).getByText(/never counts toward a plan/)).toBeTruthy();
});

test("shows no usage note where no bot's usage arrived", async () => {
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        participants: async () => PEOPLE,
        secrets: async () => [CLAUDE_KEY],
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Claude key" });
  await within(card).findByText("Ada");
  expect(within(card).queryByText(/never counts toward a plan/)).toBeNull();
});

const KEPT_USE = {
  bot: "ada",
  env: "BASE_KEY",
  protected: false,
  refused: false,
  usage: null,
};

const BASE_URL: Secret = {
  ...STRIPE,
  id: "base",
  name: "Base URL",
  uses: [
    {
      bot: "bo",
      env: "LD_AUDIT",
      protected: false,
      refused: true,
      usage: null,
    },
    KEPT_USE,
  ],
};

test("shows a use under a reserved name as refused, and renames it", async () => {
  let kept = [BASE_URL];
  const giveSecret = vi.fn(async () => {
    kept = [{ ...BASE_URL, uses: [KEPT_USE] }];
  });
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
        participants: async () => PEOPLE,
        secrets: async () => kept,
        giveSecret,
      }}
    />,
  );

  const card = await screen.findByRole("article", { name: "Base URL" });
  const refusal = await within(card).findByRole("status");
  expect(refusal.textContent).toContain("LD_AUDIT");
  expect(refusal.textContent).toContain("Refused");
  expect(within(card).getAllByRole("status")).toHaveLength(1);

  await within(card).findByRole("button", { name: "Rename LD_AUDIT for Bo" });
  press(card, "Rename LD_AUDIT for Bo");
  const form = within(card).getByRole("form", {
    name: "Rename LD_AUDIT for Bo",
  });
  expect(within(form).getByRole("button", { name: "Save" })).toHaveProperty(
    "disabled",
    true,
  );
  type(form, "New variable name", " AUDIT_URL ");
  press(form, "Save");

  await vi.waitFor(() => expect(within(card).queryByRole("status")).toBeNull());
  expect(giveSecret).toHaveBeenCalledWith("base", "bo", "AUDIT_URL");
});

test("takes back a refused use, and says why where the core would not", async () => {
  const takeBackSecret = vi
    .fn<(id: string, bot: string) => Promise<void>>()
    .mockRejectedValueOnce(new Error("the keyring is locked"))
    .mockResolvedValueOnce(undefined);
  render(
    <Secrets
      core={{
        ...stubHub,
        ...stubWorkspace,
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
