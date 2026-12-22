import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type { Core } from "./place";
import { stubCore } from "./stubCore";
import { Teams, type TeamsPart } from "./Teams";
import type { Team } from "./teams";

afterEach(cleanup);

const team = (id: string, parent = ""): Team => ({
  id,
  grn: `team/${id}`,
  name: id,
  parent: parent && `team/${parent}`,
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
    ...over,
  });

function show(core: Core, part: TeamsPart = "dashboard") {
  const showMember = vi.fn();
  render(
    <Teams
      core={core}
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
        presence: async () => [{ who: "bot/kai", status: "online" }],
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

test("narrows a team's members to bots and by name", async () => {
  show(acme([team("dev")], { dev: ["u/ann", "bot/kai"] }));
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

test("lays 200 teams out as a tree opened team by team, five deep", async () => {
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
  expect(within(list).getAllByRole("listitem")).toHaveLength(195);
  for (const id of ["a", "b", "c", "d", "e"])
    fireEvent.click(
      within(list).queryByRole("button", { name: `Teams under ${id}` }) ?? list,
    );
  expect(within(list).getByRole("button", { name: "e" })).toBeDefined();
  expect(within(list).queryByRole("button", { name: "f" })).toBeNull();

  // Found by name from anywhere in the tree.
  fireEvent.change(screen.getByRole("searchbox", { name: "Find a team" }), {
    target: { value: "f" },
  });
  expect(
    within(screen.getByRole("list", { name: "Teams" })).getByRole("button", {
      name: "f",
    }),
  ).toBeDefined();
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
