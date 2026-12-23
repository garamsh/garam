import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import { Members } from "./Members";
import type { Member } from "./organization";
import type { Team, TeamBot } from "./teamCore";

afterEach(() => {
  cleanup();
  forgetHeld();
});

// What the select's list asks of jsdom, which it does not have.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

const roleOf = (name: string) =>
  screen.findByRole("combobox", { name: `Role of ${name}` });

// Opens a member's role select, or their menu.
const open = async (trigger: Promise<HTMLElement>) =>
  fireEvent.keyDown(await trigger, { key: "Enter" });

const menuOf = (name: string) =>
  screen.findByRole("button", { name: `Menu of ${name}` });

const choose = async (name: string, role: string) => {
  await open(roleOf(name));
  fireEvent.click(await screen.findByRole("option", { name: role }));
};

const pick = async (name: string, item: string) => {
  await open(menuOf(name));
  fireEvent.click(await screen.findByRole("menuitem", { name: item }));
};

const person = (
  id: string,
  name: string,
  role: string,
  you = false,
): Member => ({
  id,
  name,
  role,
  since: "2026-12-01T00:00:00Z",
  you,
});

const people = [
  person("u-1", "Sam", "owner", true),
  person("u-2", "Bo", "member"),
  person("u-3", "Cy", "owner"),
];

function show(
  role: string,
  over: Partial<Parameters<typeof Members>[0]["core"]> = {},
) {
  const core = {
    members: vi.fn(async () => people),
    setMemberRole: vi.fn(async () => {}),
    removeMember: vi.fn(async () => {}),
    transferOwnership: vi.fn(async () => {}),
    teams: vi.fn(async (): Promise<Team[]> => []),
    teamBots: vi.fn(async (): Promise<TeamBot[]> => []),
    teamMembers: vi.fn(async (): Promise<string[]> => []),
    addTeamMember: vi.fn(async () => {}),
    ...over,
  };
  render(<Members core={core} org="o1" role={role} />);
  return core;
}

test("lists the people in a table with their roles and marks the account", async () => {
  show("owner");

  const table = await screen.findByRole("table", { name: "Members" });

  // The header's row and one for each person.
  expect(within(table).getAllByRole("row")).toHaveLength(4);
  expect(within(table).getByText("You")).toBeDefined();
  expect((await roleOf("Bo")).textContent).toBe("Member");
  // The account's own row offers nothing.
  expect(screen.queryByRole("button", { name: "Menu of Sam" })).toBeNull();
});

test("an owner changes a role and the people are read again", async () => {
  const core = show("owner");

  await choose("Bo", "Admin");
  expect(core.setMemberRole).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Change role" }));

  await waitFor(() =>
    expect(core.setMemberRole).toHaveBeenCalledWith("o1", "u-2", "admin"),
  );
  await waitFor(() => expect(core.members).toHaveBeenCalledTimes(2));
});

test("cancelling the role change leaves the role as it was", async () => {
  const core = show("owner");

  await choose("Bo", "Admin");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  expect(core.setMemberRole).not.toHaveBeenCalled();
  expect((await roleOf("Bo")).textContent).toBe("Member");
});

test("an admin cannot touch an owner or make one", async () => {
  show("admin");

  // The control: an admin changes a member's role.
  await open(roleOf("Bo"));
  expect(
    (await screen.findAllByRole("option")).map((one) => one.textContent),
  ).toEqual(["Member", "Admin"]);
  fireEvent.keyDown(screen.getByRole("listbox"), { key: "Escape" });
  expect(screen.queryByRole("combobox", { name: "Role of Cy" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Menu of Cy" })).toBeNull();
  await open(menuOf("Bo"));
  expect(
    (await screen.findAllByRole("menuitem")).map((one) => one.textContent),
  ).toEqual(["Remove member"]);
});

test("removing a member asks first, then removes them", async () => {
  const core = show("owner");

  await pick("Bo", "Remove member");
  expect(core.removeMember).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Remove member" }));

  await waitFor(() =>
    expect(core.removeMember).toHaveBeenCalledWith("o1", "u-2"),
  );
});

test("handing ownership over asks first and is the owner's alone", async () => {
  const core = show("owner");

  await pick("Bo", "Hand over ownership");
  expect(core.transferOwnership).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Hand over ownership" }));

  await waitFor(() =>
    expect(core.transferOwnership).toHaveBeenCalledWith("o1", "u-2"),
  );
  // Cy already owns the organization: nothing to hand over to them.
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  await open(menuOf("Cy"));
  expect(
    (await screen.findAllByRole("menuitem")).map((one) => one.textContent),
  ).toEqual(["Remove member"]);
});

test("says what the platform refused and shows the people as they stand", async () => {
  const core = show("owner", {
    setMemberRole: vi.fn(async () => {
      throw new Error("an organization keeps at least one owner");
    }),
  });

  await choose("Cy", "Member");
  fireEvent.click(screen.getByRole("button", { name: "Change role" }));

  expect(await screen.findByRole("alert")).toHaveProperty(
    "textContent",
    "Couldn’t change the members: an organization keeps at least one owner",
  );
  await waitFor(() => expect(core.members).toHaveBeenCalledTimes(2));
});

test("says when the people cannot be read", async () => {
  show("owner", {
    members: async () => {
      throw new Error("offline");
    },
  });

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the members: offline",
  );
});

const dev: Team = {
  id: "dev",
  grn: "team/dev",
  name: "Dev",
  parent: "",
  about: "",
  contact: "",
};
const scout: TeamBot = { id: "b-1", name: "Scout" };

const names = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => row.querySelector("[title]")?.textContent);

test("narrows the list by kind, team and role", async () => {
  show("owner", {
    teams: vi.fn(async () => [dev]),
    teamBots: vi.fn(async () => [scout]),
    teamMembers: vi.fn(async () => ["u-2", "b-1"]),
  });
  const chip = (name: RegExp) => screen.findByRole("button", { name });

  fireEvent.click(await chip(/^Bots\s*1$/));
  expect(names()).toEqual(["Scout"]);
  fireEvent.click(await chip(/^People\s*3$/));
  expect(names()).toEqual(["Sam", "Bo", "Cy"]);
  fireEvent.click(await chip(/^All\s*4$/));
  await open(screen.findByRole("combobox", { name: "Team" }));
  fireEvent.click(await screen.findByRole("option", { name: "Dev" }));
  await waitFor(() => expect(names()).toEqual(["Bo", "Scout"]));
  await open(screen.findByRole("combobox", { name: "Role" }));
  fireEvent.click(await screen.findByRole("option", { name: "Owner" }));
  expect(screen.getByText("No one matches.")).toBeTruthy();
});

test("puts a member in a team from their menu", async () => {
  const core = show("owner", { teams: vi.fn(async () => [dev]) });

  await pick("Bo", "Add to a team…");
  const dialog = await screen.findByRole("dialog");
  await open(Promise.resolve(within(dialog).getByRole("combobox")));
  fireEvent.click(await screen.findByRole("option", { name: "Dev" }));
  fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));

  await waitFor(() =>
    expect(core.addTeamMember).toHaveBeenCalledWith("o1", "dev", "u-2"),
  );
});

test("offers to read again where the members were not read", async () => {
  const members = vi
    .fn<() => Promise<Member[]>>()
    .mockRejectedValueOnce(new Error("down"))
    .mockResolvedValue(people);
  show("owner", { members });

  fireEvent.click(await screen.findByRole("button", { name: "Try again" }));

  expect(await screen.findByRole("table", { name: "Members" })).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("a team removed while the screen was away filters nothing", async () => {
  let teams = [dev];
  const core = {
    members: vi.fn(async () => people),
    setMemberRole: vi.fn(async () => {}),
    removeMember: vi.fn(async () => {}),
    transferOwnership: vi.fn(async () => {}),
    teams: vi.fn(async () => teams),
    teamBots: vi.fn(async (): Promise<TeamBot[]> => []),
    teamMembers: vi.fn(async () => ["u-2"]),
    addTeamMember: vi.fn(async () => {}),
  };
  const members = () =>
    render(
      <HeldFor account="sam">
        <Members core={core} org="o1" role="owner" />
      </HeldFor>,
    );
  const first = members();
  await open(screen.findByRole("combobox", { name: "Team" }));
  fireEvent.click(await screen.findByRole("option", { name: "Dev" }));
  await waitFor(() => expect(names()).toEqual(["Bo"]));
  first.unmount();
  teams = [];

  members();

  await waitFor(() => expect(names()).toEqual(["Sam", "Bo", "Cy"]));
});
