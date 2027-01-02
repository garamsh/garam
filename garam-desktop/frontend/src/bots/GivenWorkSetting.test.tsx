import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { GivenWorkSetting } from "./GivenWorkSetting";
import { ChosenKind, type GivenWork } from "../core/hub";
import type { Core } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { stubCore } from "../testing/stubCore";
import { registrationOf } from "../testing/stubRegisteredBots";

afterEach(cleanup);

const KIM = { id: "grn:root/iam/user/kim", name: "Kim", kind: "person" };
const OPS = { id: "grn:o1/iam/team/ops", name: "Ops", kind: "team" };

// The bot of an organization with one other member, one team and one
// other bot, whose setting is what was last saved.
const organized = (kept: GivenWork, over: Partial<Core> = {}) => {
  let now = kept;
  const saved = vi.fn(async (_bot: string, to: GivenWork) => {
    now = to;
  });
  const core = stubCore({
    registrations: async () => [
      registrationOf({
        id: "r1",
        bot: "ada",
        state: RegistrationState.StateActive,
      }),
    ],
    givenWork: async () => ({ ...now, isolated: true }),
    setGivenWork: saved,
    members: async () => [
      member("grn:root/iam/user/me", "Me", true),
      member(KIM.id, "Kim", false),
    ],
    teams: async () => [
      {
        id: "ops",
        grn: OPS.id,
        name: "Ops",
        parent: "",
        about: "",
        contact: "",
      },
    ],
    teamBots: async () => [
      { id: "grn:o1/iam/bot/r1", name: "Ada" },
      { id: "grn:o1/iam/bot/r2", name: "Ben" },
    ],
    ...over,
  });
  render(<GivenWorkSetting core={core} bot="ada" called="Ada" />);
  return saved;
};

const member = (id: string, name: string, you: boolean) => ({
  id,
  name,
  role: "member",
  since: "2026-12-01T00:00:00Z",
  you,
});

const OFF: GivenWork = { on: false, everybody: false, chosen: null };

const toggle = async () => {
  const found = await screen.findByRole("switch", {
    name: "Start Ada on work it is given",
  });
  await waitFor(() => expect(found.getAttribute("disabled")).toBeNull());
  return found;
};

test("turning it on starts nothing until whose work is chosen and saved", async () => {
  const user = userEvent.setup();
  const saved = organized(OFF);

  const found = await toggle();
  expect(found.getAttribute("aria-checked")).toBe("false");
  await user.click(found);

  const save = screen.getByRole("button", { name: "Save" });
  expect(save.getAttribute("disabled")).not.toBeNull();
  await user.click(await screen.findByRole("checkbox", { name: "Kim" }));
  await user.click(screen.getByRole("checkbox", { name: "Ops" }));
  expect(saved).not.toHaveBeenCalled();
  await user.click(save);

  expect(saved.mock.calls).toEqual([
    ["ada", { on: true, everybody: false, chosen: [KIM, OPS] }],
  ]);
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
  );
  expect((await toggle()).getAttribute("aria-checked")).toBe("true");
});

test("the owner and the bot itself are not offered", async () => {
  organized({ on: true, everybody: false, chosen: [] });

  await screen.findByRole("checkbox", { name: "Ben" });
  const names = screen
    .getAllByRole("checkbox")
    .map((one) => one.closest("label")?.textContent);
  expect(names).toEqual(["Kim", "Ops", "Ben"]);
});

test("everybody is saved without a name", async () => {
  const user = userEvent.setup();
  const saved = organized(OFF);

  await user.click(await toggle());
  await user.click(
    screen.getByRole("radio", { name: "Everybody who may write to it" }),
  );
  expect(screen.queryByRole("checkbox")).toBeNull();
  await user.click(screen.getByRole("button", { name: "Save" }));

  expect(saved.mock.calls).toEqual([
    ["ada", { on: true, everybody: true, chosen: [] }],
  ]);
});

test("turning it off is saved at once and keeps who was chosen", async () => {
  const user = userEvent.setup();
  const chosen = [{ ...KIM, kind: ChosenKind.KindPerson }];
  const saved = organized({ on: true, everybody: false, chosen });

  await user.click(await toggle());

  expect(saved.mock.calls).toEqual([
    ["ada", { on: false, everybody: false, chosen }],
  ]);
});

test("one chosen who left the organization can be taken away", async () => {
  const user = userEvent.setup();
  const lee = {
    id: "grn:root/iam/user/lee",
    name: "Lee",
    kind: ChosenKind.KindPerson,
  };
  const kim = { ...KIM, kind: ChosenKind.KindPerson };
  const saved = organized({ on: true, everybody: false, chosen: [lee, kim] });

  await user.click(await screen.findByRole("checkbox", { name: "Lee" }));
  await user.click(screen.getByRole("button", { name: "Save" }));

  expect(saved.mock.calls).toEqual([
    ["ada", { on: true, everybody: false, chosen: [kim] }],
  ]);
});

test("a change that was not saved says why and stays to be tried again", async () => {
  const user = userEvent.setup();
  organized(OFF, {
    setGivenWork: async () => {
      throw new Error("the disk is full");
    },
  });

  await user.click(await toggle());
  await user.click(
    screen.getByRole("radio", { name: "Everybody who may write to it" }),
  );
  await user.click(screen.getByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save whose work starts it: the disk is full",
  );
  expect(screen.getByRole("button", { name: "Save" })).toBeTruthy();
});

test("a bot without isolation is said to start on nothing", async () => {
  const told = "Nothing starts Ada by itself while it runs without isolation.";
  organized(OFF);
  await toggle();
  expect(screen.queryByText(told)).toBeNull();
  cleanup();

  organized(OFF, { givenWork: async () => ({ ...OFF, isolated: false }) });
  expect(await screen.findByText(told)).toBeTruthy();
});

test("a bot in no organization has no such setting", async () => {
  const registrations = vi.fn(async () => [
    registrationOf({ bot: "ben", state: RegistrationState.StateActive }),
    registrationOf({ bot: "ada", state: RegistrationState.StateEnded }),
  ]);
  const givenWork = vi.fn(async () => ({ ...OFF, isolated: true }));
  organized(OFF, { registrations, givenWork });

  await waitFor(() => expect(registrations).toHaveBeenCalled());
  await new Promise((done) => setTimeout(done, 20));
  expect(givenWork).not.toHaveBeenCalled();
  expect(screen.queryByRole("switch")).toBeNull();
});
