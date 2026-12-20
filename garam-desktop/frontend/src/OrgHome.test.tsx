import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { NodeType } from "./cowork";
import { OrgHome } from "./OrgHome";
import { RegistrationState } from "./registeredBots";
import { stubCore } from "./stubCore";
import { coworkNode, fakeCowork } from "./stubCowork";
import { registrationOf } from "./stubRegisteredBots";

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

function home(over: Parameters<typeof stubCore>[0], admin = true) {
  const did = {
    newBot: vi.fn(),
    invite: vi.fn(),
    review: vi.fn(),
    allBots: vi.fn(),
    openNode: vi.fn(),
  };
  render(
    <OrgHome
      core={stubCore({ members, ...over })}
      org={acme}
      admin={admin}
      bots={[]}
      {...did}
    />,
  );
  return did;
}

test("leaves out what is empty, and with no bot offers making one and inviting people", async () => {
  const did = home({});

  expect(await screen.findByRole("button", { name: "New bot" })).toBeDefined();
  expect(await screen.findByText("0 bots · 2 people")).toBeDefined();
  // No part stands empty: not what needs the person, not the bots,
  // not the pages changed last.
  expect(screen.queryByRole("region", { name: "Needs you" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Bots" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Recent" })).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Invite people" }));
  expect(did.invite).toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "New bot" }));
  expect(did.newBot).toHaveBeenCalled();
});

test("offers inviting people to an administrator only", async () => {
  home({}, false);

  await screen.findByRole("button", { name: "New bot" });
  expect(screen.queryByRole("button", { name: "Invite people" })).toBeNull();
});

test("lists what needs the person, the organization's bots and the pages changed last", async () => {
  const did = home({
    registrations: async () => [
      registrationOf({
        id: "r1",
        name: "Reviewer",
        bot: "reviewer",
        state: RegistrationState.StateActive,
      }),
      registrationOf({
        id: "r2",
        name: "Elsewhere",
        organization: "o2",
        state: RegistrationState.StateActive,
      }),
    ],
    orgRegistrations: async () =>
      [
        {
          slug: "ops",
          name: "Ops",
          state: "requested",
          owner: "",
          ownerName: "Rowan",
        },
        { slug: "old", name: "Old", state: "active", owner: "", ownerName: "" },
      ] as never,
    coworkSpace: () =>
      fakeCowork([
        coworkNode("Plans", NodeType.NodeDrawer),
        coworkNode("Roadmap", NodeType.NodePage, {
          changedAt: "2026-12-20T09:00:00Z",
        }),
        coworkNode("Plans/Notes", NodeType.NodePage, {
          changedAt: "2026-12-21T09:00:00Z",
        }),
      ]),
  });

  const needs = await screen.findByRole("region", { name: "Needs you" });
  expect(needs.textContent).toContain("Rowan asks to register Ops");
  expect(needs.textContent).not.toContain("Old");
  fireEvent.click(screen.getByRole("button", { name: "Review" }));
  expect(did.review).toHaveBeenCalled();

  const bots = await screen.findByRole("region", { name: "Bots" });
  expect(bots.textContent).toContain("Reviewer");
  expect(bots.textContent).not.toContain("Elsewhere");
  expect(screen.queryByRole("button", { name: "New bot" })).toBeNull();

  const recent = await screen.findByRole("region", { name: "Recent" });
  expect(
    [...recent.querySelectorAll("li")].map(
      (one) => one.querySelector(".truncate")?.textContent,
    ),
  ).toEqual(["Notes", "Roadmap"]);
  fireEvent.click(screen.getByRole("button", { name: /^Roadmap/ }));
  expect(did.openNode).toHaveBeenCalledWith("n-Roadmap");
});
