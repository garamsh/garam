import { HeldFor, forgetHeld, useHeld } from "@garam/design/hooks/use-held";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { botPageTab } from "../bots/BotProfile";
import {
  type BotSkillsSource,
  botSkillsPort,
  SkillsLine,
  SkillsOfBot,
} from "./botSkills";
import type { Bot } from "../core/place";
import { type Registration, RegistrationState } from "../core/registeredBots";

beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
});

afterEach(() => {
  cleanup();
  forgetHeld();
});

const kept = (id: string, over: Record<string, unknown> = {}) => ({
  id,
  name: id,
  summary: `what ${id} does`,
  kind: "own",
  allBots: false,
  bots: ["ada"],
  allOff: false,
  off: null,
  ...over,
});

const applied = (id: string, target: unknown, over = {}) => ({
  id,
  name: id,
  summary: `what ${id} does`,
  on: true,
  version: 1,
  target,
  ...over,
});

const DEV = "grn:acme/iam/group/dev";

function calls(own = true, items = [kept("mine")]) {
  return {
    skills: vi.fn(async () => items),
    orgReferences: vi.fn(async (): Promise<object[]> => []),
    ownBots: vi.fn(async (ids: string[]) => (own ? ids : [])),
    garamSkill: vi.fn(async () => "what garam says"),
    switch: vi.fn(async () => {}),
    switchAll: vi.fn(async () => {}),
    teams: vi.fn(async () => [
      { id: "dev", grn: DEV, name: "Dev" },
      { id: "ops", grn: "grn:acme/iam/group/ops", name: "Ops" },
    ]),
    teamMembers: vi.fn(async (_org: string, team: string) =>
      team === "dev" ? ["grn:acme/iam/bot/ada-slug"] : [],
    ),
    organizations: vi.fn(async () => [{ id: "acme", name: "Acme" }]),
    participants: vi.fn(async () => []),
    public: vi.fn(async () => ({ items: [], readAt: "0001-01-01", state: "" })),
  };
}

const org = {
  list: vi.fn(async () => ({
    mayApply: false,
    items: [
      applied("whole", { all: true }),
      applied("devs", { teams: [DEV] }),
      applied("ops", { teams: ["grn:acme/iam/group/ops"] }),
      applied("off", { all: true }, { on: false }),
      applied("draft", undefined, { version: undefined }),
      applied("waits", { all: true }),
      applied("newer-waits", { all: true }),
    ],
  })),
  waiting: vi.fn(async () => [
    { skill: "waits" },
    { skill: "newer-waits", accepted: { version: 1, body: "as accepted" } },
  ]),
  version: vi.fn(async () => ({ body: "as in use" })),
};

const source = (library = calls(), account: string | undefined = "sam") =>
  ({ library, skills: org, account }) as unknown as BotSkillsSource;

const ada = { name: "ada" } as Bot;

const seated = async () =>
  [
    {
      organization: "acme",
      slug: "ada-slug",
      seat: "s1",
      bot: "ada",
      state: RegistrationState.StateActive,
    },
  ] as Registration[];

const none = async () => [] as Registration[];

test("lists the person's own skills of the bot, and those given to all their bots", async () => {
  const library = calls(true, [
    kept("this"),
    kept("this-off", { off: ["ada"] }),
    kept("another", { bots: ["bo"] }),
    kept("every", { allBots: true, bots: null, kind: "public" }),
    kept("every-off", { allBots: true, bots: null, allOff: true }),
  ]);
  const read = await botSkillsPort(source(library), ada, true, none).skills();

  expect(read.own.map((one) => [one.id, one.on])).toEqual([
    ["this", true],
    ["this-off", false],
  ]);
  expect(read.every.map((one) => [one.id, one.on, one.public])).toEqual([
    ["every", true, true],
    ["every-off", false, false],
  ]);
});

test("turns a skill off for this bot alone, and one of all bots off for all", async () => {
  const library = calls(true, [
    kept("this"),
    kept("every", { allBots: true, bots: null, off: ["ada"] }),
  ]);
  const port = botSkillsPort(source(library), ada, true, none);

  await port.change("this", false);
  expect(library.switch).toHaveBeenLastCalledWith("this", "ada", false);
  expect(library.switchAll).not.toHaveBeenCalled();

  await port.change("every", false);
  expect(library.switchAll).toHaveBeenLastCalledWith("every", false);
  expect(library.switch).toHaveBeenCalledTimes(1);

  await port.change("every", true);
  expect(library.switchAll).toHaveBeenLastCalledWith("every", true);
  expect(library.switch).toHaveBeenLastCalledWith("every", "ada", true);
});

test("gives a seat's bot what its organization applied to it and its owner accepted", async () => {
  const read = await botSkillsPort(source(), ada, false, seated).skills();

  expect(read.own).toEqual([]);
  expect(read.every).toEqual([]);
  expect(read.organization?.name).toBe("Acme");
  expect(read.organization?.skills.map((one) => one.id)).toEqual([
    "whole",
    "newer-waits",
  ]);
  expect(
    read.teams.map((team) => [team.name, team.skills.map((one) => one.id)]),
  ).toEqual([["Dev", ["devs"]]]);
  expect(org.waiting).toHaveBeenCalledWith("sam", "acme", "s1");
});

test("gives a bot of a cluster the version in use, with no acceptance asked", async () => {
  org.waiting.mockClear();
  const placed = { name: "ada", garam: { org: "acme", id: "ada-slug" } } as Bot;
  const read = await botSkillsPort(source(), placed, false, none).skills();

  expect(read.organization?.skills.map((one) => one.id)).toContain("waits");
  expect(org.waiting).not.toHaveBeenCalled();
});

test("answers no skill of a bot that is in no organization and not the person's", async () => {
  const read = await botSkillsPort(source(), ada, false, none).skills();

  expect(read).toEqual({
    own: [],
    every: [],
    teams: [],
    garam: "what garam says",
  });
});

test("reads the text the bot is given: the person's own, the accepted one and the one in use", async () => {
  const mine = calls(true, [kept("mine", { body: "as kept" })]);
  const own = botSkillsPort(source(mine), ada, true, none);
  const seat = botSkillsPort(source(), ada, false, seated);

  expect(await own.read!("mine")).toBe("as kept");
  expect(await seat.read!("newer-waits")).toBe("as accepted");
  expect(await seat.read!("whole")).toBe("as in use");
  expect(org.version).toHaveBeenLastCalledWith("sam", "acme", "whole", 1);
  await expect(own.read!("gone")).rejects.toThrow();
});

test("says of a text from outside that garam checked none of it", async () => {
  const library = calls(true, [
    kept("theirs", { kind: "public", body: "Do it." }),
    kept("written", { body: "Do that." }),
  ]);
  render(tab(source(library)));

  fireEvent.click(await screen.findByRole("button", { name: "written" }));
  expect(await screen.findByRole("dialog")).toBeDefined();
  expect(screen.queryByText(/garam has not checked/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));

  fireEvent.click(screen.getByRole("button", { name: "theirs" }));

  expect(await screen.findByText(/garam has not checked/)).toBeDefined();
});

const tab = (from: BotSkillsSource, registrations = none) => (
  <SkillsOfBot
    from={from}
    bot={ada}
    called="Ada"
    about=""
    registrations={registrations}
    counted={() => {}}
  />
);

test("offers to add a skill to the person's own bot, and none to a seat's", async () => {
  render(tab(source()));

  expect(await screen.findByText("mine")).toBeDefined();
  expect(screen.getByRole("button", { name: "Add skill" })).toBeDefined();
  cleanup();

  render(tab(source(calls(false)), seated));

  expect(await screen.findByText("whole")).toBeDefined();
  expect(screen.queryByText("mine")).toBeNull();
  expect(screen.queryByRole("button", { name: "Add skill" })).toBeNull();
});

function Held() {
  const [held] = useHeld<string>(botPageTab("ada"), "doing");
  return <p>tab {held}</p>;
}

test("says how many skills the bot has, and leads to the tab of its page", async () => {
  const open = vi.fn();
  render(
    <HeldFor account="sam">
      <SkillsLine from={source()} bot={ada} registrations={none} open={open} />
      <Held />
    </HeldFor>,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Skills 1" }));

  expect(open).toHaveBeenCalled();
  expect(screen.getByText("tab skills")).toBeDefined();
});

test("gives every bot the text of garam's own", async () => {
  for (const own of [true, false]) {
    const read = await botSkillsPort(source(), ada, own, none).skills();

    expect(read.garam).toBe("what garam says");
  }
});

test("lists the organizations' skills turned on for the person's bot, and none that is gone", async () => {
  const referred = (skill: string, over = {}) => ({
    org: "acme",
    skill,
    version: 1,
    name: skill,
    summary: "",
    body: `text of ${skill}`,
    state: "",
    allBots: false,
    bots: ["ada"],
    newer: null,
    ...over,
  });
  const library = {
    ...calls(true, []),
    orgReferences: vi.fn(async () => [
      referred("ordering"),
      referred("everyones", { allBots: true, bots: null }),
      referred("others", { bots: ["bo"] }),
      referred("gone", { state: "gone" }),
      referred("unread", { state: "unread", name: "" }),
      referred("denied", { state: "denied", name: "" }),
    ]),
  };
  const port = botSkillsPort(source(library), ada, true, none);

  const read = await port.skills();

  expect(read.referred).toMatchObject([
    {
      name: "Acme",
      skills: [
        { name: "ordering", unread: false },
        { name: "everyones", unread: false },
        { name: "", unread: true },
        { name: "", unread: true, denied: true },
      ],
    },
  ]);
  expect(await port.read!(read.referred![0]!.skills[0]!.id)).toBe(
    "text of ordering",
  );
  render(tab(source(library)));
  expect(await screen.findByText("From all of Acme")).toBeDefined();
  expect(screen.getByText("It cannot be read now")).toBeDefined();
  expect(
    screen.getByText("You do not have permission to read it"),
  ).toBeDefined();
});

const RAISES = "Bots that already receive it move to this version too.";

test("says that adding a skill moves the bots that read an older version", async () => {
  for (const [accepted, said] of [
    [1, true],
    [2, false],
  ] as const) {
    const library = {
      ...calls(true, []),
      orgReferences: vi.fn(async () => [
        {
          org: "acme",
          skill: "whole",
          version: accepted,
          name: "whole",
          summary: "",
          body: "",
          state: "",
          allBots: false,
          bots: ["bo"],
          newer: null,
        },
      ]),
      previewOrg: vi.fn(async () => ({
        name: "whole",
        summary: "",
        body: "text of whole",
        version: 2,
        seen: "seen",
      })),
    };
    render(tab(source(library)));
    fireEvent.click(await screen.findByRole("button", { name: "Add skill" }));
    const theirs = await screen.findByRole("tab", { name: "Acme" });
    fireEvent.mouseDown(theirs);
    fireEvent.click(theirs);
    fireEvent.click(await screen.findByRole("button", { name: "Add whole" }));

    expect(await screen.findByText("text of whole")).toBeDefined();
    expect(screen.queryByText(RAISES) !== null).toBe(said);
    cleanup();
    forgetHeld();
  }
});
