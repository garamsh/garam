import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core } from "../core/place";
import { fakeCowork } from "../testing/stubCowork";
import { type TaskCalls, taskCalls } from "../core/tasks";
import { stubCore } from "../testing/stubCore";
import { Teams, type TeamsPart } from "./Teams";
import { readMembers } from "@garam/design/teams/tree";
import type { Team } from "../core/teamCore";

afterEach(cleanup);

const team = (id: string, parent = ""): Team => ({
  id,
  grn: `team/${id}`,
  name: id,
  parent: parent && `team/${parent}`,
  about: "",
  contact: "",
});

const person = (id: string, name: string) => ({
  id,
  name,
  role: "member",
  since: "2026-12-01T00:00:00Z",
  you: false,
});

// Acme's teams and who each holds; a team absent from `holds` does not
// answer.
const acme = (
  teams: Team[],
  holds: Record<string, string[]> = {},
  over: Partial<Core> = {},
) =>
  stubCore({
    teams: async () => teams,
    teamMembers: async (_org, id) => {
      if (!holds[id]) throw new Error("no answer");
      return holds[id];
    },
    members: async () => [person("u/ann", "Ann"), person("u/bo", "Bo")],
    teamBots: async () => [{ id: "bot/kai", name: "Kai" }],
    checkPermissions: async (_org, checks) =>
      checks.map((check) => ({ ...check, decision: "allow" })),
    ...over,
  });

function show(core: Core, part: TeamsPart = "dashboard", account?: string) {
  const showMember = vi.fn();
  render(
    <Teams
      core={core}
      account={account}
      org="o1"
      part={part}
      show={() => {}}
      showMember={showMember}
    >
      {null}
    </Teams>,
  );
  return { showMember };
}

const unassigned = () => screen.findByRole("region", { name: "In no team" });

const card = async (name: string) =>
  (await screen.findByRole("heading", { level: 2, name })).closest("li")!;

test("opens a team’s ⋯ menu on a right click on its card", async () => {
  show(acme([team("dev")], { dev: [] }));
  const dev = await card("dev");

  fireEvent.contextMenu(dev);

  expect(await screen.findByRole("menuitem", { name: "Rename" })).toBeDefined();
});

test("opens the menu of a team under another on a long press", async () => {
  show(acme([team("eng"), team("web", "eng")], {}), "teams");
  fireEvent.click(await screen.findByRole("button", { name: "eng" }));
  const under = (await screen.findByRole("button", { name: "web" })).closest(
    "li",
  )!;
  vi.useFakeTimers();

  fireEvent.pointerDown(under, { pointerType: "touch" });
  act(() => vi.advanceTimersByTime(500));
  vi.useRealTimers();

  expect(await screen.findByRole("menuitem", { name: "Rename" })).toBeDefined();
});

test("opens a team’s ⋯ menu on a right click on its row in the list", async () => {
  show(acme([team("dev")], { dev: [] }), "teams");
  const row = (await screen.findByRole("button", { name: "dev" })).closest(
    "li",
  )!;

  fireEvent.contextMenu(row);

  expect(await screen.findByRole("menuitem", { name: "Rename" })).toBeDefined();
});

test("counts those of the teams under a team on its card, and lists who is in none", async () => {
  show(
    acme([team("dev"), team("web", "dev")], {
      dev: ["u/ann"],
      web: ["bot/kai", "u/ann"],
    }),
  );

  const dev = await card("dev");
  // Ann, who is in both, once, and Kai of the team under.
  await within(dev).findByText("A");
  expect(
    dev.querySelectorAll('[data-slot="avatar"], [data-slot="bot-avatar"]'),
  ).toHaveLength(2);
  // Only the top of the tree has a card.
  expect(screen.queryByRole("heading", { level: 2, name: "web" })).toBeNull();
  const rest = await unassigned();
  expect(await within(rest).findByText("Bo")).toBeDefined();
  expect(within(rest).queryByText("Ann")).toBeNull();
});

test("says a team’s members were not read, and guesses nobody is in no team", async () => {
  show(acme([team("dev"), team("sales")], { dev: ["u/ann"] }));

  const rest = await unassigned();
  expect((await within(rest).findByRole("alert")).textContent).toBe(
    "Couldn’t read every team, so who is in none isn’t known.",
  );
  expect(within(rest).queryByRole("listitem")).toBeNull();
  expect(within(rest).getByRole("heading").textContent).toBe("In no team");
  expect((await card("sales")).textContent).toContain(
    "Couldn’t read the members",
  );
  // The control: the team that answered still shows who it holds.
  expect((await card("dev")).textContent).not.toContain("Couldn’t read");
});

test("gives no count of a team whose own teams did not all answer", async () => {
  show(acme([team("dev"), team("web", "dev")], { dev: ["u/ann"] }));
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  expect(
    await screen.findByRole("heading", { level: 2, name: "Members" }),
  ).toBeDefined();
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the members",
  );
});

test("draws the status a member reported, and none for one who reported nothing", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["u/ann", "bot/kai"] },
      {
        presence: async () => [
          {
            who: "bot/kai",
            status: "online",
            doing: "",
            judged: "",
            reason: "",
          },
        ],
      },
    ),
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  const rows = await screen.findByRole("list", { name: "Members" });
  expect(
    await within(rows).findAllByRole("img", { name: "Online" }),
  ).toHaveLength(1);
  expect(
    await screen.findByRole("heading", { level: 2, name: "Members 2" }),
  ).toBeDefined();
});

test("says why a cluster's bot is marked as not there", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["bot/kai"] },
      {
        presence: async () => [
          {
            who: "bot/kai",
            status: "offline",
            doing: "",
            judged: "Unknown",
            reason: "PlaceUnreachable",
          },
        ],
      },
    ),
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  const rows = await screen.findByRole("list", { name: "Members" });
  expect(
    await within(rows).findByRole("img", { name: "Place offline" }),
  ).toBeDefined();
});

test("draws a bot at work with the mark that turns", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["bot/kai"] },
      {
        presence: async () => [
          {
            who: "bot/kai",
            status: "working",
            doing: "",
            judged: "",
            reason: "",
          },
        ],
      },
    ),
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  const rows = await screen.findByRole("list", { name: "Members" });
  const mark = await within(rows).findByRole("img", { name: "Working" });
  expect(mark.dataset.status).toBe("working");
});

test("narrows a team's members to bots and by name", async () => {
  // More than ten, so the screen offers to find one by name.
  const others = Array.from({ length: 9 }, (_, i) => `u/${i}`);
  show(acme([team("dev")], { dev: ["u/ann", "bot/kai", ...others] }));
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  const rows = await screen.findByRole("list", { name: "Members" });
  await within(rows).findByText("Ann");

  fireEvent.click(screen.getByRole("button", { name: "Bots" }));
  expect(within(rows).queryByText("Ann")).toBeNull();
  expect(within(rows).getByText("Kai")).toBeDefined();

  fireEvent.change(screen.getByRole("searchbox", { name: "Find a member" }), {
    target: { value: "zz" },
  });
  expect(within(rows).queryByText("Kai")).toBeNull();
  expect(screen.getByText("Nothing matches.")).toBeDefined();
});

test("makes a team, and says why the platform refused one", async () => {
  const createTeam = vi.fn(async () => {
    throw new Error("x", { cause: { code: "group.too_deep" } });
  });
  show(acme([], {}, { createTeam }));
  fireEvent.click(await screen.findByRole("button", { name: "New team" }));
  const dialog = await screen.findByRole("dialog", { name: "New team" });
  fireEvent.change(within(dialog).getByRole("textbox", { name: "Name" }), {
    target: { value: " Ops " },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Create" }));

  expect((await within(dialog).findByRole("alert")).textContent).toBe(
    "Couldn’t change the team: Teams go no deeper than five levels.",
  );
  expect(createTeam).toHaveBeenCalledWith("o1", "Ops", "");
});

test("writes to a team from its page, and says it was sent", async () => {
  const mailTeam = vi
    .fn()
    .mockRejectedValueOnce(new Error("refused"))
    .mockResolvedValue(undefined);
  show(acme([team("dev")], { dev: [] }, { mailTeam }));
  fireEvent.click(
    within(await card("dev")).getByRole("button", { name: "dev" }),
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "Message the team" }),
  );
  const form = await screen.findByRole("dialog", { name: "Message to dev" });
  const send = within(form).getByRole("button", { name: "Send" });
  expect(send.hasAttribute("disabled")).toBe(true);
  fireEvent.change(within(form).getByLabelText("Message"), {
    target: { value: "  The build is red.  " },
  });

  fireEvent.click(send);
  expect((await within(form).findByRole("alert")).textContent).toBe(
    "Not sent: refused",
  );
  fireEvent.click(send);

  expect((await screen.findByRole("status")).textContent).toBe(
    "Your message was sent.",
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(mailTeam).toHaveBeenLastCalledWith("o1", "dev", "The build is red.");
});

test("lays 200 teams out as a tree opened team by team, past five deep", async () => {
  const deep = ["a", "b", "c", "d", "e", "f"].map((id, i, all) =>
    team(id, all[i - 1]),
  );
  const many = Array.from({ length: 194 }, (_, i) => team(`t${i}`));
  show(
    acme(
      [...deep, ...many],
      Object.fromEntries([...deep, ...many].map((one) => [one.id, []])),
    ),
    "teams",
  );

  const list = await screen.findByRole("list", { name: "Teams" });
  // Looked up by label and text: a lookup by role and name reads every
  // one of these rows' buttons each time, and takes most of a test's time.
  const fold = (id: string) =>
    within(list).queryByLabelText(`Teams under ${id}`);
  const named = (name: string) =>
    within(list).getByText(name, { selector: "button" });
  expect(list.children).toHaveLength(195);
  for (const id of ["a", "b", "c", "d", "e"]) {
    const button = fold(id);
    if (button) fireEvent.click(button);
  }
  // What is deeper than the platform makes a tree is shown too.
  expect(named("f")).toBeDefined();
  expect(fold("f")).toBeNull();

  // Found by name from anywhere in the tree.
  fireEvent.change(screen.getByLabelText("Search teams"), {
    target: { value: "f" },
  });
  expect(named("f")).toBeDefined();
});

test("shows 300 members of one team, and a long name", async () => {
  const long = "Overseas card approval failures and their retry policy";
  const ids = Array.from({ length: 300 }, (_, i) => `u/${i}`);
  show(
    acme(
      [{ ...team("dev"), name: long }],
      { dev: ids },
      {
        members: async () => ids.map((id) => person(id, id)),
      },
    ),
  );
  fireEvent.click(await screen.findByRole("button", { name: long }));

  expect(
    await screen.findByRole("heading", { level: 2, name: "Members 300" }),
  ).toBeDefined();
  expect(
    within(screen.getByRole("list", { name: "Members" })).getAllByRole(
      "listitem",
    ),
  ).toHaveLength(300);
});

test("draws teams that are each under the other at the top", async () => {
  const core = acme([team("a", "b"), team("b", "a"), team("c", "a")], {
    a: ["u/ann"],
    b: ["u/bo"],
    c: [],
  });
  show(core);

  expect(await card("a")).toBeDefined();
  expect(await card("b")).toBeDefined();
  expect(screen.queryByRole("heading", { level: 2, name: "c" })).toBeNull();
});

test("keeps the parent a move can’t read, as what it shows", async () => {
  const moveTeam = vi.fn(async () => {});
  show(acme([team("web", "gone")], { web: [] }, { moveTeam }), "dashboard");
  fireEvent.pointerDown(
    await screen.findByRole("button", { name: "Actions for web" }),
    { button: 0, pointerType: "mouse" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Move" }));
  const dialog = await screen.findByRole("dialog", { name: "Move web" });
  const to = within(dialog).getByRole<HTMLSelectElement>("combobox");
  expect(to.selectedOptions[0].textContent).toBe(
    "The team it is under (can’t be read)",
  );
  fireEvent.click(within(dialog).getByRole("button", { name: "Move" }));
  await waitFor(() =>
    expect(moveTeam).toHaveBeenCalledWith("o1", "web", "team/gone"),
  );
});

test("draws the teams where the bots can’t be read, and says so", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["u/ann", "grn:o1/iam/bot/kai"] },
      {
        teamBots: async () => {
          throw new Error("no");
        },
      },
    ),
  );

  expect(await card("dev")).toBeDefined();
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the bots",
  );
});

test("moves the focus to a team’s title, and back to its card", async () => {
  show(acme([team("dev"), team("web", "dev")], { dev: [], web: [] }));
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  await waitFor(() => expect(document.activeElement?.textContent).toBe("dev"));
  expect(document.activeElement?.tagName).toBe("H1");
  fireEvent.click(screen.getByRole("button", { name: /^web/ }));
  await waitFor(() => expect(document.activeElement?.textContent).toBe("web"));

  fireEvent.click(screen.getByRole("button", { name: "dev" }));
  expect(document.activeElement?.getAttribute("data-team")).toBe("web");
  fireEvent.click(screen.getByRole("button", { name: "Teams" }));
  expect(document.activeElement?.getAttribute("data-team")).toBe("dev");
});

test("removes a member from the team that holds them, and moves a team", async () => {
  const removeTeamMember = vi.fn(async () => {});
  const moveTeam = vi.fn(async () => {});
  show(
    acme(
      [team("dev"), team("web", "dev"), team("ops")],
      { dev: [], web: ["u/ann"], ops: [] },
      { removeTeamMember, moveTeam },
    ),
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  const rows = await screen.findByRole("list", { name: "Members" });
  fireEvent.pointerDown(
    await within(rows).findByRole("button", { name: "Actions for Ann" }),
    { button: 0, pointerType: "mouse" },
  );
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Remove from web" }),
  );
  const confirm = await screen.findByRole("dialog", {
    name: "Remove Ann from web?",
  });
  expect(removeTeamMember).not.toHaveBeenCalled();
  fireEvent.click(within(confirm).getByRole("button", { name: "Remove" }));
  await waitFor(() =>
    expect(removeTeamMember).toHaveBeenCalledWith("o1", "web", "u/ann"),
  );

  fireEvent.pointerDown(
    // The first of the two, one for a phone's bar and one beside the title.
    screen.getAllByRole("button", { name: "Actions for dev" })[0],
    { button: 0, pointerType: "mouse" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Move" }));
  const dialog = await screen.findByRole("dialog", { name: "Move dev" });
  fireEvent.change(within(dialog).getByRole("combobox"), {
    target: { value: "team/ops" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Move" }));
  await waitFor(() =>
    expect(moveTeam).toHaveBeenCalledWith("o1", "dev", "team/ops"),
  );
});

test("offers nothing the account may not do", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["u/ann"] },
      {
        checkPermissions: async (_org, checks) =>
          checks.map((check) => ({ ...check, decision: "deny" })),
      },
    ),
  );
  await card("dev");
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "New team" })).toBeNull(),
  );
  fireEvent.contextMenu(await card("dev"));
  expect(screen.queryByRole("menuitem")).toBeNull();
});

test("keeps what one batch of checks refused when another is not answered", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  // Enough teams that their checks take two requests.
  const teams = Array.from({ length: 11 }, (_, n) => team(`t${n}`));
  let batches = 0;
  show(
    acme(
      teams,
      {},
      {
        checkPermissions: async (_org, checks) => {
          // The seats ask beside the teams' own checks.
          if (checks[0].action === "iam:bot.register") return [];
          if (batches++ > 0) throw new Error("no answer");
          return checks.map((check) => ({ ...check, decision: "deny" }));
        },
      },
    ),
  );
  await waitFor(() => expect(batches).toBe(2));
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "New team" })).toBeNull(),
  );
});

test("deletes a team once it is confirmed", async () => {
  const deleteTeam = vi.fn(async () => {});
  show(acme([team("dev")], { dev: [] }, { deleteTeam }));
  fireEvent.contextMenu(await card("dev"));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Delete" }));
  const dialog = await screen.findByRole("dialog", { name: "Delete dev?" });
  expect(deleteTeam).not.toHaveBeenCalled();
  fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(deleteTeam).toHaveBeenCalledWith("o1", "dev"));
});

test("draws the teams where the people can’t be read, and reads again when asked", async () => {
  let fails = true;
  show(
    acme(
      [team("dev")],
      { dev: ["u/ann"] },
      {
        teams: async () => {
          if (fails) throw new Error("no answer");
          return [team("dev")];
        },
        members: async () => {
          throw new Error("refused");
        },
      },
    ),
  );
  const again = await screen.findByRole("button", { name: "Try again" });
  fails = false;
  fireEvent.click(again);
  await card("dev");
  expect(screen.getByText("Couldn’t read the people.")).toBeDefined();
});

test("drops what an organization answers after another was chosen", async () => {
  let answer: (teams: Team[]) => void = () => {};
  const core = acme(
    [],
    {},
    {
      teams: (org) =>
        org === "o1"
          ? new Promise<Team[]>((resolve) => {
              answer = resolve;
            })
          : Promise.resolve([team("new")]),
      teamMembers: async () => [],
    },
  );
  const teams = (org: string) => (
    <Teams
      core={core}
      org={org}
      part="dashboard"
      show={() => {}}
      showMember={() => {}}
    >
      {null}
    </Teams>
  );
  const { rerender } = render(teams("o1"));
  rerender(teams("o2"));
  expect(await card("new")).toBeDefined();

  await act(async () => answer([team("old")]));
  expect(screen.queryByRole("heading", { level: 2, name: "old" })).toBeNull();
});

test("asks for the members of no more than eight teams at once", async () => {
  const waiting: (() => void)[] = [];
  let most = 0;
  const found = vi.fn();
  const read = readMembers(
    Array.from({ length: 20 }, (_, i) => team(`t${i}`)),
    () =>
      new Promise<string[]>((resolve) => {
        waiting.push(() => resolve([]));
        most = Math.max(most, waiting.length);
      }),
    found,
    () => false,
  );
  while (found.mock.calls.length < 20) {
    await act(async () => waiting.shift()?.());
  }
  await read;
  expect(most).toBe(8);
});

test("keeps what was unfolded and searched after a team is opened and left", async () => {
  const under = team("web", "eng");
  const many = [
    team("eng"),
    under,
    ...Array.from({ length: 25 }, (_, i) => team(`t${i}`)),
  ];
  show(acme(many, {}), "teams");
  const list = () => screen.getByRole("list", { name: "Teams" });

  fireEvent.click(
    await screen.findByRole("button", { name: "Teams under eng" }),
  );
  fireEvent.click(within(list()).getByRole("button", { name: "web" }));
  fireEvent.click(await screen.findByRole("button", { name: "Teams" }));

  expect(within(list()).getByRole("button", { name: "web" })).toBeDefined();

  const find = () => screen.getByRole("searchbox", { name: "Search teams" });
  fireEvent.change(find(), { target: { value: "web" } });
  fireEvent.click(within(list()).getByRole("button", { name: "web" }));
  fireEvent.click(await screen.findByRole("button", { name: "Teams" }));

  expect((find() as HTMLInputElement).value).toBe("web");
  expect(within(list()).getByRole("button", { name: "web" })).toBeDefined();
});

test("keeps the views where there is no team, and lists who is there", async () => {
  show(acme([], {}), "dashboard");

  expect(await screen.findByRole("button", { name: "New team" })).toBeDefined();
  expect(screen.getByRole("tab", { name: "List" })).toBeDefined();
  expect(screen.getByRole("region", { name: "In no team" })).toBeDefined();
});

test("says of a member the line they wrote, and their role where they wrote none", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["u/ann", "u/bo"] },
      { abouts: async () => ({ "u/ann": "Sets the direction" }) },
    ),
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  const rows = await screen.findByRole("list", { name: "Members" });
  expect(await within(rows).findByText("Sets the direction")).toBeDefined();
  expect(within(rows).getAllByText("Member")).toHaveLength(1);
});

test("writes a task from a team’s page for who receives the team’s mail", async () => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  const made = vi.fn<TaskCalls["create"]>(
    async () =>
      ({
        page: "t1",
        title: "Fix the retry",
        status: "todo",
        stage: "yours",
        assignee: { id: "u/bo", name: "Bo", bot: false, you: false },
        requestedBy: { id: "u/ann", name: "Ann", bot: false },
        last: {
          id: "m1",
          move: "assign",
          by: { id: "u/ann", name: "Ann", bot: false },
          at: "2026-12-22T09:00:00Z",
        },
        questions: 0,
        moves: [],
      }) as never,
  );
  const calls: TaskCalls = {
    ...taskCalls,
    drafts: async () => [],
    keepDraft: async () => {},
    dropDraft: async () => {},
    create: made,
  };
  show(
    acme(
      [{ ...team("dev"), contact: "u/bo" }],
      { dev: ["u/ann", "u/bo"] },
      {
        tasks: calls,
        coworkSpace: () => ({
          ...fakeCowork([]),
          people: async () => [
            { id: "u/ann", name: "Ann", bot: false, you: true },
            { id: "u/bo", name: "Bo", bot: false, you: false },
          ],
        }),
      },
    ),
    "dashboard",
    "u/ann",
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  await within(await screen.findByRole("list", { name: "Members" })).findByText(
    "Bo",
  );

  fireEvent.click(screen.getByRole("button", { name: "Give a task" }));
  fireEvent.change(await screen.findByRole("textbox", { name: "Task title" }), {
    target: { value: "Fix the retry" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Create" }));

  expect(await screen.findByText("The task was given.")).toBeDefined();
  expect(made).toHaveBeenCalledOnce();
  expect(JSON.stringify(made.mock.calls[0])).toContain('"assignee":"u/bo"');
});

test("offers to add a member in the middle of a team that holds none", async () => {
  show(acme([team("dev")], { dev: [] }));

  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  await screen.findByText("No members yet");
  fireEvent.click(screen.getByRole("button", { name: "Add member" }));
  expect(await screen.findByRole("dialog")).toBeDefined();
});

test("writes a task for one who may be given it, not for a bot that may not", async () => {
  show(
    acme(
      [{ ...team("dev"), contact: "bot/kai" }],
      { dev: ["bot/kai", "u/bo"] },
      {
        tasks: { ...taskCalls, drafts: async () => [] },
        coworkSpace: () => ({
          ...fakeCowork([]),
          people: async () => [
            { id: "u/ann", name: "Ann", bot: false, you: true },
            { id: "u/bo", name: "Bo", bot: false, you: false },
          ],
        }),
      },
    ),
    "dashboard",
    "u/ann",
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  await within(await screen.findByRole("list", { name: "Members" })).findByText(
    "Bo",
  );

  fireEvent.click(screen.getByRole("button", { name: "Give a task" }));

  const to = await screen.findByRole("button", { name: /Assignee/ });
  expect(to.textContent).toContain("Bo");
});

test("says the people are not read, and does not open the window by itself later", async () => {
  let answer: (people: unknown[]) => void = () => {};
  show(
    acme(
      [team("dev")],
      { dev: ["u/bo"] },
      {
        tasks: { ...taskCalls, drafts: async () => [] },
        coworkSpace: () => ({
          ...fakeCowork([]),
          people: () =>
            new Promise((done) => {
              answer = done as typeof answer;
            }),
        }),
      },
    ),
    "dashboard",
    "u/ann",
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  await within(await screen.findByRole("list", { name: "Members" })).findByText(
    "Bo",
  );

  fireEvent.click(screen.getByRole("button", { name: "Give a task" }));
  await screen.findByText("The people a task may go to are not read yet.");
  await act(async () =>
    answer([{ id: "u/ann", name: "Ann", bot: false, you: true }]),
  );

  expect(screen.queryByRole("textbox", { name: "Task title" })).toBeNull();
  expect(
    screen.queryByText("The people a task may go to are not read yet."),
  ).toBeNull();
});

test("sends no task until someone is picked to do it", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["bot/kai"] },
      {
        tasks: { ...taskCalls, drafts: async () => [] },
        coworkSpace: () => ({
          ...fakeCowork([]),
          people: async () => [
            { id: "u/ann", name: "Ann", bot: false, you: true },
          ],
        }),
      },
    ),
    "dashboard",
    "u/ann",
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));
  await within(await screen.findByRole("list", { name: "Members" })).findByText(
    "Kai",
  );

  fireEvent.click(screen.getByRole("button", { name: "Give a task" }));
  fireEvent.change(await screen.findByRole("textbox", { name: "Task title" }), {
    target: { value: "Fix the retry" },
  });

  const send = screen.getByRole<HTMLButtonElement>("button", {
    name: "Create",
  });
  expect(send.disabled).toBe(true);
});

test("draws the members before the lines they say of themselves answer", async () => {
  show(
    acme(
      [team("dev")],
      { dev: ["u/bo"] },
      { abouts: () => new Promise(() => {}) },
    ),
  );

  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  await within(await screen.findByRole("list", { name: "Members" })).findByText(
    "Bo",
  );
});

test.each([
  ["takes public skills", true],
  ["does not take public skills", false],
])("a team has a Skills tab, over a server that %s", async (_server, takes) => {
  const item = {
    id: "mail",
    version: 1,
    name: { ko: "메일", en: "Mail replies" },
    summary: { ko: "", en: "" },
    categories: [],
    body: "b",
    left: 0,
    source: { author: "a", repository: "r", path: "p", commit: "c" },
    license: { spdx: "MIT", text: "t" },
    seen: "s",
  };
  show(
    acme(
      [team("dev")],
      { dev: [] },
      {
        skills: {
          list: async () => ({ mayApply: true, items: [] }),
        } as unknown as Core["skills"],
        library: {
          orgReferences: async () => [],
          organizations: async () => [],
          takesPublic: async () => takes,
          public: async () => ({
            items: [item],
            readAt: new Date().toISOString(),
            state: "current",
          }),
        } as unknown as Core["library"],
      },
    ),
    "teams",
    "grn:user:sam",
  );
  fireEvent.click(await screen.findByRole("button", { name: "dev" }));

  fireEvent.mouseDown(await screen.findByRole("tab", { name: /Skills/ }), {
    button: 0,
  });
  fireEvent.click(await screen.findByRole("button", { name: "Add skill" }));
  await screen.findByRole("dialog");

  if (takes)
    expect(await screen.findByRole("tab", { name: "Public" })).toBeDefined();
  else {
    // The organization's own are still picked from.
    expect(screen.queryByRole("tab", { name: "Public" })).toBeNull();
  }
});

const parts = (within_: Element) =>
  [...within_.querySelectorAll("img")].map((image) => image.src).join(" ");

test("a registered bot is drawn with the look garam answers", async () => {
  show(
    acme(
      [team("launch")],
      { launch: ["bot/kai"] },
      {
        teamBots: async () => [
          {
            id: "bot/kai",
            name: "Kai",
            look: { color: "lime", head: "hardhat" },
          },
        ],
      },
    ),
  );
  const launch = await card("launch");
  await waitFor(() => expect(parts(launch)).toContain("body-lime"));
  expect(parts(launch)).toContain("head-hardhat");
});

test("every card keeps the room of each part, so a row's parts start level", async () => {
  show(
    acme(
      [team("dev"), team("ops")],
      { dev: ["u/ann"], ops: [] },
      { abouts: async () => ({ dev: "Builds the product" }) },
    ),
  );
  await screen.findByText("No members yet");

  const list = screen.getByRole("list", { name: "Teams" });
  const parts = [...list.children].map((card) =>
    [...card.children].map((part) => part.className),
  );

  expect(parts).toHaveLength(2);
  expect(parts[0]).toHaveLength(3);
  expect(parts[1]).toEqual(parts[0]);
});
