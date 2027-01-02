import { expect, it, vi } from "vitest";

import { RegistrationState } from "../core/registeredBots";
import type { Registration } from "../core/registeredBots";
import type { SpamLine } from "./arrivalsPort";
import { spamReader } from "./spam";

const registration = (slug: string, state: RegistrationState) =>
  ({ organization: "seum", slug, state }) as Registration;
const line = (id: string) => ({
  id,
  subject: id,
  with: [],
  lastAt: "2027-01-02T09:00:00Z",
});
const named = (lines: readonly SpamLine[]) =>
  lines.map(({ org, bot, thread }) => `${org}/${bot}/${thread.id}`);

it("reads the folder of each bot once, and leaves one that fails for later", async () => {
  const emailSpam = vi.fn(async (_org: string, bot: string) => {
    if (bot === "down") throw new Error("no connection");
    return [line(`of ${bot}`)];
  });
  const lines = await spamReader({
    registrations: async () => [
      registration("roa", RegistrationState.StateActive),
      registration("down", RegistrationState.StateActive),
      registration("ended", RegistrationState.StateEnded),
    ],
    emailSpam,
  })([
    "grn:seum/iam/bot/roa/email-thread/t1#email=e1",
    "grn:hanbit/iam/bot/cloud/email-thread/t2",
    "grn:seum/iam/task/t1",
  ]);
  expect(emailSpam.mock.calls).toEqual([
    ["seum", "roa"],
    ["seum", "down"],
    ["hanbit", "cloud"],
  ]);
  expect(named(lines)).toEqual(["seum/roa/of roa", "hanbit/cloud/of cloud"]);
});

it("keeps what it read of a bot while that is not read again", async () => {
  const active = [
    registration("roa", RegistrationState.StateActive),
    registration("mina", RegistrationState.StateActive),
  ];
  const core = {
    registrations: vi.fn(async () => active),
    emailSpam: vi.fn(async (_org: string, bot: string) => [line(`${bot} 1`)]),
  };
  const read = spamReader(core);
  await read([]);

  core.emailSpam.mockImplementation(async (_org, bot) => {
    if (bot === "roa") throw new Error("no connection");
    return [line(`${bot} 2`)];
  });
  const halves = ["seum/roa/roa 1", "seum/mina/mina 2"];
  expect(named(await read([]))).toEqual(halves);
  expect(named(await read([]))).toEqual(halves);

  // Nor are the bots forgotten where who they are is not read.
  core.registrations.mockRejectedValueOnce(new Error("locked"));
  expect(named(await read([]))).toEqual(halves);

  // One that is the person's no more is.
  core.registrations.mockResolvedValue([active[1]!]);
  expect(named(await read([]))).toEqual(["seum/mina/mina 2"]);
});

it("reads those of the links where the registrations are not read", async () => {
  const lines = await spamReader({
    registrations: async () => {
      throw new Error("locked");
    },
    emailSpam: async () => [line("t9")],
  })(["grn:hanbit/iam/bot/cloud/email-thread/t2"]);
  expect(lines).toHaveLength(1);
});
