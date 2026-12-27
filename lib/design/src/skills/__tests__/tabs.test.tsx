import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { BotsProvider } from "../../bots/env";
import { BotPage } from "../../bots/profile";
import { BotSkillsTab, type BotSkills } from "../bot-skills";
import { type SkillsEnv, SkillsProvider } from "../env";
import type { LibraryPort, OwnSkill, PublicSkill } from "../library-port";
import type { Skill, SkillsPort } from "../port";
import { TeamSkillsTab } from "../team-skills";

afterEach(cleanup);

class Stale extends Error {}

const env: SkillsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  why: (error) => (error as Error).message,
  stale: (error) => error instanceof Stale,
  when: (at) => at,
};

const item = (id: string, on?: boolean) => ({
  id,
  name: `name-${id}`,
  summary: `about ${id}`,
  on,
});

const given = (of: Partial<BotSkills> = {}): BotSkills => ({
  own: [item("own", true), item("off", false)],
  every: [item("every", true)],
  teams: [{ name: "Sales", skills: [item("team")] }],
  organization: { name: "Garam", skills: [item("org")] },
  declared: ["from-file"],
  ...of,
});

const open = (of: Partial<PublicSkill> = {}): PublicSkill => ({
  id: "p1",
  version: 2,
  sha256: "aaa",
  name: "minutes",
  summary: "writes up a meeting",
  body: "Write notes",
  categories: ["docs"],
  left: 0,
  author: "octo",
  repository: "https://github.com/octo/skills",
  path: "minutes",
  commit: "0123456789abcdef",
  license: { spdx: "MIT", text: "Permission is granted" },
  ...of,
});

const own = (of: Partial<OwnSkill> = {}): OwnSkill => ({
  id: "o1",
  sha256: "s1",
  name: "replies",
  summary: "answers mail",
  body: "one",
  origin: { kind: "own" },
  bots: ["b9"],
  ...of,
});

function libraryPort(of: Partial<LibraryPort> = {}) {
  return {
    browse: vi.fn(async () => ({
      public: [open()],
      publicAsOf: new Date().toISOString(),
      organization: [],
    })),
    add: vi.fn(async () => undefined),
    mine: vi.fn(async (): Promise<OwnSkill[]> => []),
    retarget: vi.fn(async () => undefined),
    ...of,
  };
}

function bot({
  data = given(),
  library,
  seat,
}: {
  data?: BotSkills;
  library?: ReturnType<typeof libraryPort>;
  seat?: boolean;
} = {}) {
  const port = {
    skills: vi.fn(async () => data),
    change: vi.fn(async () => undefined),
  };
  const counted = vi.fn();
  render(
    <SkillsProvider env={env}>
      <BotSkillsTab
        port={port}
        bot={{ id: "b1", name: "Loa", about: "meeting notes" }}
        library={library}
        seat={seat}
        counted={counted}
      />
    </SkillsProvider>,
  );
  return { port, counted };
}

const region = (name: string) => screen.queryByRole("region", { name });
const found = (name: string) => screen.findByRole("region", { name });

describe("a bot's skills", () => {
  test("are grouped by where they are from, with switches on the person's own", async () => {
    const user = userEvent.setup();
    const { port, counted } = bot();
    const mine = await found("skills.bot.only Loa");
    expect(within(mine).getAllByRole("switch")).toHaveLength(2);
    expect(within(mine).getByText("from-file")).toBeVisible();
    expect(within(mine).getByText("skills.tag.declared")).toBeVisible();
    const all = region("skills.bot.every")!;
    for (const name of ["skills.from.team Sales", "skills.from.org Garam"])
      expect(within(region(name)!).queryByRole("switch")).toBeNull();
    await vi.waitFor(() => expect(counted).toHaveBeenLastCalledWith(6));
    await user.click(
      within(mine).getByRole("switch", { name: "skills.switch name-off" }),
    );
    expect(port.change).toHaveBeenCalledWith("off", true);
    await vi.waitFor(() =>
      expect(within(all).getByRole("switch")).toBeEnabled(),
    );
    await user.click(within(all).getByRole("switch"));
    expect(port.change).toHaveBeenCalledWith("every", false);
  });

  test("draws no group that holds nothing", async () => {
    bot({
      data: given({
        own: [],
        declared: [],
        every: [],
        teams: [{ name: "Sales", skills: [] }],
        organization: undefined,
      }),
    });
    await vi.waitFor(() =>
      expect(screen.queryByRole("status")).not.toBeInTheDocument(),
    );
    expect(screen.queryAllByRole("region")).toHaveLength(0);
    expect(screen.queryByText("skills.bot.garam")).toBeNull();
  });

  test("shows only what a seat's bot received, and no way to add", async () => {
    bot({ seat: true, library: libraryPort() });
    await found("skills.from.org Garam");
    expect(region("skills.bot.only Loa")).toBeNull();
    expect(region("skills.bot.every")).toBeNull();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByRole("button", { name: "skills.add" })).toBeNull();
  });

  test("says a seat's bot that received nothing has none", async () => {
    bot({ seat: true, data: { own: [], every: [], teams: [] } });
    expect(await screen.findByText("skills.none")).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
  });

  test("shows garam's own text when it is pressed", async () => {
    const user = userEvent.setup();
    bot({ data: given({ garam: "be brief" }) });
    await user.click(
      await screen.findByRole("button", { name: "skills.bot.garam" }),
    );
    expect(screen.getByRole("dialog")).toHaveTextContent("be brief");
  });

  test("adds a public one only after its text is shown", async () => {
    const user = userEvent.setup();
    const library = libraryPort();
    bot({ library });
    await user.click(await screen.findByRole("button", { name: "skills.add" }));
    await user.click(
      await screen.findByRole("tab", { name: "skills.pick.public" }),
    );
    await user.click(
      screen.getByRole("button", { name: "library.add minutes" }),
    );
    expect(library.add).not.toHaveBeenCalled();
    const dialog = screen.getByRole("dialog");
    expect(await within(dialog).findByText("library.unchecked")).toBeVisible();
    expect(dialog).toHaveTextContent("Write notes");
    await user.click(
      within(dialog).getByRole("button", { name: "library.add" }),
    );
    expect(library.add).toHaveBeenCalledWith({
      source: { kind: "public", id: "p1", version: 2 },
      sha256: "aaa",
      to: { bots: ["b1"] },
    });
  });

  test("gives one the person keeps to this bot too", async () => {
    const user = userEvent.setup();
    const library = libraryPort({ mine: vi.fn(async () => [own()]) });
    bot({ library });
    await user.click(await screen.findByRole("button", { name: "skills.add" }));
    await user.click(
      await screen.findByRole("tab", { name: "skills.pick.mine" }),
    );
    await user.click(
      screen.getByRole("button", { name: "library.add replies" }),
    );
    await user.click(
      await screen.findByRole("button", { name: "library.add" }),
    );
    expect(library.retarget).toHaveBeenCalledWith("o1", ["b9", "b1"]);
    expect(library.add).not.toHaveBeenCalled();
  });

  test("says the public list was never read, not that it is empty", async () => {
    const user = userEvent.setup();
    const library = libraryPort({
      browse: vi.fn(async () => ({ public: [], organization: [] })),
    });
    bot({ library });
    await user.click(await screen.findByRole("button", { name: "skills.add" }));
    await user.click(
      await screen.findByRole("tab", { name: "skills.pick.public" }),
    );
    expect(screen.getByText("library.unread")).toBeVisible();
    expect(screen.queryByText("library.none")).toBeNull();
  });

  test("does not add from an old public list", async () => {
    const user = userEvent.setup();
    const library = libraryPort({
      browse: vi.fn(async () => ({
        public: [open()],
        publicAsOf: "2020-01-01T00:00:00Z",
        organization: [],
      })),
    });
    bot({ library });
    await user.click(await screen.findByRole("button", { name: "skills.add" }));
    await user.click(
      await screen.findByRole("tab", { name: "skills.pick.public" }),
    );
    await user.click(
      screen.getByRole("button", { name: "library.add minutes" }),
    );
    expect(
      await screen.findByRole("button", { name: "library.add" }),
    ).toBeDisabled();
  });
});

const applied = (id: string, of: Partial<Skill> = {}): Skill => ({
  id,
  name: `name-${id}`,
  summary: `about ${id}`,
  page: "here",
  on: true,
  version: 3,
  target: { teams: ["t1"] },
  ...of,
});

function team(mayApply: boolean, items: Skill[]) {
  const port = {
    skills: vi.fn(async () => ({ mayApply, items })),
    change: vi.fn(async () => undefined),
    version: vi.fn(async () => ({
      name: "name-other",
      summary: "",
      body: "the text",
    })),
  };
  render(
    <SkillsProvider env={env}>
      <TeamSkillsTab
        port={port as unknown as SkillsPort}
        org="g1"
        orgName="Garam"
        team={{ id: "t1", name: "Sales" }}
      />
    </SkillsProvider>,
  );
  return port;
}

const ITEMS = [
  applied("ours"),
  applied("off", { on: false, target: { teams: ["t1", "t2"] } }),
  applied("all", { target: { all: true } }),
  applied("other", { target: { teams: ["t2"] } }),
  applied("never", { version: undefined }),
];

describe("a team's skills", () => {
  test("lists the team's and the organization's", async () => {
    const user = userEvent.setup();
    const port = team(true, ITEMS);
    const ours = await found("Sales");
    expect(within(ours).getAllByRole("switch")).toHaveLength(2);
    expect(within(ours).getByText("skills.tag.shared")).toBeVisible();
    expect(
      within(ours).getByRole("switch", { name: "skills.switch name-off" }),
    ).not.toBeChecked();
    const everyone = region("skills.from.org Garam")!;
    expect(within(everyone).getByText("name-all")).toBeVisible();
    expect(within(everyone).queryByRole("switch")).toBeNull();
    expect(screen.queryByText("name-never")).toBeNull();
    await user.click(
      within(ours).getByRole("switch", { name: "skills.switch name-ours" }),
    );
    expect(port.change).toHaveBeenCalledWith("g1", "ours", { on: false });
  });

  test("gives a member without permission no switch and no adding", async () => {
    team(false, ITEMS);
    await found("Sales");
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByRole("button", { name: "skills.add" })).toBeNull();
    expect(screen.queryByText("name-off")).toBeNull();
  });

  test("says when there is none", async () => {
    team(false, []);
    expect(await screen.findByText("skills.none")).toBeVisible();
    expect(screen.queryAllByRole("region")).toHaveLength(0);
  });

  test("adds the team to a skill after its text, keeping the others", async () => {
    const user = userEvent.setup();
    const port = team(true, ITEMS);
    await user.click(await screen.findByRole("button", { name: "skills.add" }));
    await user.click(
      screen.getByRole("button", { name: "library.add name-other" }),
    );
    const dialog = screen.getByRole("dialog");
    expect(await within(dialog).findByText("the text")).toBeVisible();
    await user.click(
      within(dialog).getByRole("button", { name: "library.add" }),
    );
    expect(port.change).toHaveBeenCalledWith("g1", "other", {
      on: true,
      seen: 3,
      target: { teams: ["t2", "t1"], others: undefined },
    });
  });
});

describe("a bot's page", () => {
  test("moves between its tabs by keyboard", async () => {
    const user = userEvent.setup();
    render(
      <BotsProvider env={{ t: (word) => word }}>
        <BotPage
          avatar={<span />}
          name="Loa"
          doing={<p>doing</p>}
          skills={() => <p>the skills</p>}
          settings={<p>settings</p>}
        />
      </BotsProvider>,
    );
    expect(screen.getByText("the skills")).not.toBeVisible();
    await user.tab();
    expect(screen.getByRole("tab", { name: "botProfile.doing" })).toHaveFocus();
    await user.keyboard("{ArrowRight}");
    expect(screen.getByText("the skills")).toBeVisible();
  });
});
