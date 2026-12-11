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
  SecretState,
} from "./hub";
import { Secrets } from "./Secrets";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";

afterEach(cleanup);

const PEOPLE = [
  { id: "ada", kind: Kind.KindBot, name: "Ada", role: "", soul: "", look: "" },
  { id: "bo", kind: Kind.KindBot, name: "Bo", role: "", soul: "", look: "" },
];

const STRIPE: Secret = {
  id: "stripe",
  name: "Stripe",
  sites: ["api.stripe.com", "*.stripe.com"],
  uses: [
    { bot: "ada", env: "", protected: true },
    { bot: "bo", env: "STRIPE_KEY", protected: false },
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
        ...stubOrganization,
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
    "Ada",
    "BoNot protectedSTRIPE_KEY",
  ]);
});

test("adds a secret, and shows its value nowhere after", async () => {
  let kept: Secret[] = [];
  const addSecret = vi.fn(async ({ name, sites }: NewSecret) => {
    kept = [{ id: "stripe", name, sites, uses: [] }];
    return { ...done, secret: kept[0] };
  });
  render(
    <Secrets core={{ ...stubHub, secrets: async () => kept, addSecret }} />,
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
    sites: ["api.stripe.com", "*.stripe.com"],
  });
  expect(screen.queryByRole("form", { name: "New secret" })).toBeNull();
  expect(document.body.innerHTML).not.toContain("fake-test-value-not-a-key");

  // A form opened again holds nothing of the last one.
  fireEvent.click(screen.getByRole("button", { name: "New secret" }));
  expect(screen.getByLabelText<HTMLInputElement>("Value").value).toBe("");
});

test("adds no secret without a name, a value and a site", async () => {
  render(<Secrets core={stubHub} />);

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
        ...stubOrganization,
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
        ...stubOrganization,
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
      core={{ ...stubHub, secrets: async () => [kept], changeSecret }}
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
  });
});

test("removes a secret once the owner says so again", async () => {
  let kept = [STRIPE];
  const removeSecret = vi.fn(async () => {
    kept = [];
    return done;
  });
  render(
    <Secrets core={{ ...stubHub, secrets: async () => kept, removeSecret }} />,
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
        ...stubOrganization,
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
