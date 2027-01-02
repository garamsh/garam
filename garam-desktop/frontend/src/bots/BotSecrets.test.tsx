import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { type Secret, SecretKind } from "../core/hub";
import { stubCore } from "../testing/stubCore";
import { BotSecrets } from "./BotSecrets";

afterEach(cleanup);

const secret = (
  id: string,
  uses: { bot: string; forWorkers?: boolean }[],
): Secret => ({
  id,
  name: id,
  kind: SecretKind.KindHTTP,
  allowedModels: [],
  limits: { tokensPerDay: 0 },
  sites: [],
  uses: uses.map((use) => ({ ...use, usage: null, spent: false })),
  unread: false,
});

const SECRETS = [
  secret("Photos", [{ bot: "loa", forWorkers: true }]),
  secret("Card", [{ bot: "loa", forWorkers: false }]),
  secret("Model key", [{ bot: "loa" }]),
  secret("Another's", [{ bot: "ken", forWorkers: true }]),
];

const switchOf = (name: string) =>
  screen.findByRole("switch", { name: `Give ${name} to workers too` });

test("lists what this bot holds and can pass on, as each is set", async () => {
  const core = { ...stubCore(), secrets: async () => SECRETS };
  render(<BotSecrets core={core} bot="loa" called="Loa" />);

  expect((await switchOf("Photos")).getAttribute("aria-checked")).toBe("true");
  expect((await switchOf("Card")).getAttribute("aria-checked")).toBe("false");
  expect(screen.getAllByRole("switch")).toHaveLength(2);
});

test("a press sets the switch and reads the list again", async () => {
  let on = true;
  const set = vi.fn(async (_id: string, _bot: string, next: boolean) => {
    on = next;
  });
  const core = {
    ...stubCore(),
    secrets: async () => [secret("Photos", [{ bot: "loa", forWorkers: on }])],
    setSecretForWorkers: set,
  };
  render(<BotSecrets core={core} bot="loa" called="Loa" />);

  fireEvent.click(await switchOf("Photos"));

  expect(set).toHaveBeenCalledWith("Photos", "loa", false);
  await waitFor(async () =>
    expect((await switchOf("Photos")).getAttribute("aria-checked")).toBe(
      "false",
    ),
  );
});

test("a switch that could not be set stays as it was and says so", async () => {
  const core = {
    ...stubCore(),
    secrets: async () => SECRETS,
    setSecretForWorkers: async () => {
      throw new Error("refused");
    },
  };
  render(<BotSecrets core={core} bot="loa" called="Loa" />);

  fireEvent.click(await switchOf("Photos"));

  await screen.findByRole("alert");
  await waitFor(async () =>
    expect((await switchOf("Photos")).getAttribute("aria-checked")).toBe(
      "true",
    ),
  );
});
