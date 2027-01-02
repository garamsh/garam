import { expect, it, vi } from "vitest";

import { RegistrationState } from "../core/registeredBots";
import type { Registration } from "../core/registeredBots";
import { readSpam } from "./spam";

const registration = (slug: string, state: RegistrationState) =>
  ({ organization: "seum", slug, state }) as Registration;
const line = (id: string) => ({
  id,
  subject: id,
  with: [],
  lastAt: "2027-01-02T09:00:00Z",
});

it("reads the folder of each bot once, and leaves one that fails for later", async () => {
  const emailSpam = vi.fn(async (_org: string, bot: string) => {
    if (bot === "down") throw new Error("no connection");
    return [line(`of ${bot}`)];
  });
  const lines = await readSpam(
    {
      registrations: async () => [
        registration("roa", RegistrationState.StateActive),
        registration("down", RegistrationState.StateActive),
        registration("ended", RegistrationState.StateEnded),
      ],
      emailSpam,
    },
    [
      "grn:seum/iam/bot/roa/email-thread/t1#email=e1",
      "grn:hanbit/iam/bot/cloud/email-thread/t2",
      "grn:seum/iam/task/t1",
    ],
  );
  expect(emailSpam.mock.calls).toEqual([
    ["seum", "roa"],
    ["seum", "down"],
    ["hanbit", "cloud"],
  ]);
  expect(lines.map((one) => [one.org, one.bot, one.thread.id])).toEqual([
    ["seum", "roa", "of roa"],
    ["hanbit", "cloud", "of cloud"],
  ]);
});

it("reads those of the links where the registrations are not read", async () => {
  const lines = await readSpam(
    {
      registrations: async () => {
        throw new Error("locked");
      },
      emailSpam: async () => [line("t9")],
    },
    ["grn:hanbit/iam/bot/cloud/email-thread/t2"],
  );
  expect(lines).toHaveLength(1);
});
