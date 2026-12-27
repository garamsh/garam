import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { NodeType } from "../core/coworkCore";
import { OrgHome } from "./OrgHome";
import { RegistrationState } from "../core/registeredBots";
import { stubCore } from "../testing/stubCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { registrationOf } from "../testing/stubRegisteredBots";

afterEach(cleanup);

const acme = {
  id: "o1",
  name: "Acme",
  joinedAt: "2026-12-11T10:00:00Z",
  registered: [],
};
const members = async () =>
  [
    { id: "u1", name: "Minji", role: "admin", you: true },
    { id: "u2", name: "Rowan", role: "member", you: false },
  ] as never;

function home(over: Parameters<typeof stubCore>[0]) {
  const did = {
    review: vi.fn(),
    openNode: vi.fn(),
    nothing: vi.fn(),
  };
  render(
    <OrgHome
      core={stubCore({ members, ...over })}
      org={acme}
      account="u1"
      {...did}
    />,
  );
  return did;
}

test("gives way to the chats where there is nothing for today", async () => {
  const did = home({});

  await vi.waitFor(() => expect(did.nothing).toHaveBeenCalledTimes(1));
  expect(screen.queryByRole("list", { name: "Today" })).toBeNull();
});

test("lists the next to-do, the next meeting and the last page a bot changed, one line each", async () => {
  const did = home({
    coworkSpace: () =>
      fakeCowork([
        coworkNode("Read the notes", NodeType.NodeTodo),
        coworkNode("Past review", NodeType.NodeSchedule, {
          schedule: { start: "2020-01-01T09:00:00Z", attendees: ["owner"] },
        }),
        coworkNode("Release meeting", NodeType.NodeSchedule, {
          schedule: { start: "2099-01-01T05:00:00Z", attendees: ["owner"] },
        }),
        coworkNode("Release notes", NodeType.NodePage, {
          editor: "loa",
          changedAt: "2026-12-20T09:00:00Z",
        }),
        // Changed later, by the person: not a bot's work.
        coworkNode("Own draft", NodeType.NodePage, {
          changedAt: "2026-12-21T09:00:00Z",
        }),
      ]),
  });

  const today = await screen.findByRole("list", { name: "Today" });
  const lines = [...today.querySelectorAll("li .truncate")].map(
    (one) => one.textContent,
  );
  expect(lines).toEqual([
    "Read the notes",
    "Release meeting",
    "Loa changed Release notes",
  ]);
  fireEvent.click(screen.getByRole("button", { name: /^Release meeting/ }));
  expect(did.openNode).toHaveBeenCalledWith("n-Release_meeting");
  expect(did.nothing).not.toHaveBeenCalled();
});

const registrations = async () => [
  registrationOf({
    id: "r1",
    name: "Reviewer",
    bot: "reviewer",
    state: RegistrationState.StateActive,
  }),
];
const seat = (id: string, name: string, state: string) =>
  ({
    id,
    name,
    state,
    request: { id: `q-${id}`, member: "Rowan", version: 1 },
  }) as never;

test("lists the applications the Inbox answers, and stays while it does", async () => {
  const did = home({
    registrations,
    checkPermissions: async (_org, checks) =>
      checks.map((check) => ({ ...check, decision: "allow" })),
    orgSeats: async () => [
      seat("s1", "Ops", "applied"),
      seat("s2", "Old", "filled"),
    ],
  });

  const needs = await screen.findByRole("region", { name: "Needs you" });
  expect(needs.textContent).toContain("Rowan");
  expect(needs.textContent).toContain("Ops");
  expect(needs.textContent).not.toContain("Old");
  expect(await screen.findByText("1 bots, 2 people")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Review" }));
  expect(did.review).toHaveBeenCalled();
  expect(did.nothing).not.toHaveBeenCalled();
});

test("offers no review where the person may answer nothing", async () => {
  const did = home({
    checkPermissions: async (_org, checks) =>
      checks.map((check) => ({ ...check, decision: "deny" })),
    orgSeats: async () => [seat("s1", "Ops", "applied")],
  });

  await vi.waitFor(() => expect(did.nothing).toHaveBeenCalled());
  expect(screen.queryByRole("button", { name: "Review" })).toBeNull();
});
