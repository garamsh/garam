import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { OrgAdmin } from "./OrgAdmin";
import { OrgPeople } from "./OrgPeople";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const acme = {
  id: "o1",
  name: "Acme",
  joinedAt: "2026-12-11T10:00:00Z",
  registered: [],
};

const members = async () => [
  {
    id: "u1",
    name: "Sam",
    role: "owner",
    since: "2026-12-01T00:00:00Z",
    you: true,
  },
  {
    id: "u2",
    name: "Ada",
    role: "member",
    since: "2026-12-05T00:00:00Z",
    you: false,
  },
];

test("People lists who is in the organization and what each is", async () => {
  render(
    <OrgPeople
      core={stubCore({ members })}
      org={acme}
      role="member"
      admin={false}
      manage={() => {}}
      changed={() => {}}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));
  expect(await screen.findByRole("heading", { name: "Ada" })).toBeDefined();
  expect(screen.getAllByText("Member").length).toBeGreaterThan(0);
  expect(
    screen.queryByRole("button", { name: "Invite or manage members ›" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "Members" })).toBeNull();
});

test("People shows an administrator the way to manage the members", async () => {
  const manage = vi.fn();
  render(
    <OrgPeople
      core={stubCore({ members })}
      org={acme}
      role="admin"
      admin
      manage={manage}
      changed={() => {}}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "Invite or manage members ›" }),
  );
  expect(manage).toHaveBeenCalled();
});

test("Admin opens its sections from its menu and its cards, with no second way to Products", async () => {
  const show = vi.fn();
  render(
    <OrgAdmin
      core={stubCore({ members })}
      org={acme}
      role="admin"
      section="overview"
      show={show}
      changed={() => {}}
    />,
  );
  const nav = screen.getByRole("navigation", { name: "Admin of Acme" });
  expect(
    within(nav)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual([
    "Overview",
    "Members",
    "Groups and leads",
    "Bots and clusters",
    "Requests",
    "Access log",
    "Settings",
  ]);
  expect(screen.queryByRole("button", { name: /Products/ })).toBeNull();
  // The count holds its place until it is read, and opens Members.
  const people = screen.getByRole("button", { name: /^People/ });
  expect(people.querySelector("[data-slot=skeleton]")).not.toBeNull();
  expect(await within(people).findByText("2")).toBeDefined();
  fireEvent.click(people);
  expect(show).toHaveBeenCalledWith("members");
  fireEvent.click(
    within(nav).getByRole("button", { name: "Groups and leads" }),
  );
  expect(show).toHaveBeenCalledWith("groups");
});

test("People tells an administrator how many invitations wait, and a member nothing", async () => {
  const waiting = async () => [
    {
      id: "i1",
      role: "member",
      createdBy: "",
      createdAt: "2026-12-11T09:00:00Z",
      expiresAt: "2026-12-18T09:00:00Z",
    },
  ];
  const manage = vi.fn();
  const { unmount } = render(
    <OrgPeople
      core={stubCore({ members, orgInvitations: waiting })}
      org={acme}
      role="admin"
      admin
      manage={manage}
      changed={() => {}}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "Invitations waiting: 1 ›" }),
  );
  expect(manage).toHaveBeenCalled();
  unmount();

  render(
    <OrgPeople
      core={stubCore({ members, orgInvitations: waiting })}
      org={acme}
      role="member"
      admin={false}
      manage={() => {}}
      changed={() => {}}
    />,
  );
  await screen.findByRole("button", { name: /Ada/ });
  expect(screen.queryByText(/Invitations waiting/)).toBeNull();
});
