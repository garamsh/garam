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

test("lists the people with their roles and marks the account", async () => {
  show("owner");

  const list = await screen.findByRole("list", { name: "Members" });

  expect(within(list).getAllByRole("listitem")).toHaveLength(3);
  expect(within(list).getByText("You")).toBeDefined();
  expect((screen.getByLabelText("Role of Bo") as HTMLSelectElement).value).toBe(
    "member",
  );
});

test("an owner changes a role and the people are read again", async () => {
  const core = show("owner");

  fireEvent.change(await screen.findByLabelText("Role of Bo"), {
    target: { value: "admin" },
  });
  expect(core.setMemberRole).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Change role" }));

  await waitFor(() =>
    expect(core.setMemberRole).toHaveBeenCalledWith("o1", "u-2", "admin"),
  );
  await waitFor(() => expect(core.members).toHaveBeenCalledTimes(2));
});

test("cancelling the role change leaves the role as it was", async () => {
  const core = show("owner");

  fireEvent.change(await screen.findByLabelText("Role of Bo"), {
    target: { value: "admin" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  expect(core.setMemberRole).not.toHaveBeenCalled();
  expect((screen.getByLabelText("Role of Bo") as HTMLSelectElement).value).toBe(
    "member",
  );
});

test("an admin cannot touch an owner or make one", async () => {
  show("admin");

  await screen.findByLabelText("Role of Bo");

  // The control: an admin changes a member's role.
  expect(
    Array.from(
      (screen.getByLabelText("Role of Bo") as HTMLSelectElement).options,
    ).map((option) => option.value),
  ).toEqual(["member", "admin"]);
  expect(screen.queryByLabelText("Role of Cy")).toBeNull();
  expect(screen.queryByRole("button", { name: "Remove Cy" })).toBeNull();
  expect(screen.queryByRole("button", { name: /Hand over/ })).toBeNull();
});

test("removing a member asks first, then removes them", async () => {
  const core = show("owner");

  fireEvent.click(await screen.findByRole("button", { name: "Remove Bo" }));
  expect(core.removeMember).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Remove member" }));

  await waitFor(() =>
    expect(core.removeMember).toHaveBeenCalledWith("o1", "u-2"),
  );
});

test("handing ownership over asks first and is the owner's alone", async () => {
  const core = show("owner");

  fireEvent.click(
    await screen.findByRole("button", { name: "Hand over ownership to Bo" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Hand over ownership" }));

  await waitFor(() =>
    expect(core.transferOwnership).toHaveBeenCalledWith("o1", "u-2"),
  );
  // Cy already owns the organization: nothing to hand over to them.
  expect(
    screen.queryByRole("button", { name: "Hand over ownership to Cy" }),
  ).toBeNull();
});

test("says what the platform refused and shows the people as they stand", async () => {
  const core = show("owner", {
    setMemberRole: vi.fn(async () => {
      throw new Error("an organization keeps at least one owner");
    }),
  });

  fireEvent.change(await screen.findByLabelText("Role of Cy"), {
    target: { value: "member" },
  });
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
