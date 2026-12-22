import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Members } from "./Members";
import type { Member } from "./organization";

afterEach(cleanup);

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
