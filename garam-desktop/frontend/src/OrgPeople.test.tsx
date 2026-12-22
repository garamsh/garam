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
import type { Bot } from "./place";
import { RegistrationState } from "./registeredBots";
import { stubCore } from "./stubCore";
import { registrationOf } from "./stubRegisteredBots";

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
      chat={() => {}}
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
      chat={() => {}}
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
      chat={() => {}}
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
      chat={() => {}}
    />,
  );
  await screen.findByRole("button", { name: /Ada/ });
  expect(screen.queryByText(/Invitations waiting/)).toBeNull();
});

test("People lists the bots on the organization's clusters with the others, and Chat opens one's chat", async () => {
  const chat = vi.fn();
  render(
    <OrgPeople
      core={stubCore({
        members,
        chatBots: async () => [
          {
            grn: "grn:o1/iam/bot/cb",
            org: "o1",
            name: "Cleo",
            namespace: "",
            instance: "grn:o1/iam/instance/lab",
            instanceName: "lab-1",
          },
        ],
      })}
      org={acme}
      role="member"
      admin={false}
      manage={() => {}}
      changed={() => {}}
      chat={chat}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^CleoBot$/ }));

  expect(screen.getByRole("heading", { name: "Cleo" })).toBeDefined();
  // The bot chosen is the one row marked.
  expect(
    [...document.querySelectorAll("[aria-current]")].map((e) => e.textContent),
  ).toEqual(["CleoBot"]);
  expect(screen.getByTitle("lab-1").textContent).toBe("Organization cluster");
  fireEvent.click(screen.getByRole("button", { name: "People" }));
  expect(screen.queryByRole("button", { name: /^CleoBot$/ })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "All" }));
  fireEvent.click(screen.getByRole("button", { name: /^CleoBot$/ }));
  fireEvent.click(screen.getByRole("button", { name: "Chat" }));
  expect(chat).toHaveBeenCalledWith("grn:o1/iam/bot/cb");
});

// Acme's People with one bot registered, which this PC holds or not.
const withScribe = (held: Partial<Bot>[]) => {
  const core = stubCore({
    members,
    registrations: async () => [
      registrationOf({
        id: "b",
        name: "Scribe",
        bot: "scribe",
        state: RegistrationState.StateActive,
        // What garam was told before the bot's AI changed.
        ai: { engine: "codex", company: "OpenAI", model: "gpt-9" },
      }),
    ],
    listBots: async () => ({
      state: "read" as never,
      bots: held as Bot[],
      detail: "",
      user: "",
      daemonOlder: false,
    }),
  });
  render(
    <OrgPeople
      core={core}
      org={acme}
      role="member"
      admin={false}
      manage={() => {}}
      changed={() => {}}
      chat={() => {}}
    />,
  );
};

test("People says the AI a bot of this PC runs on now, whatever garam was told before", async () => {
  withScribe([{ name: "scribe", harness: "claude-code", model: "opus-5-5" }]);
  fireEvent.click(await screen.findByRole("button", { name: /^Scribe/ }));

  expect(await screen.findByText(/^Anthropic · /)).toBeDefined();
  expect(screen.queryByText(/OpenAI/)).toBeNull();
  expect(screen.getByText("On this PC")).toBeDefined();
});

test("People says garam's answer for a bot that is not on this PC, and not that it runs here", async () => {
  withScribe([]);
  fireEvent.click(await screen.findByRole("button", { name: /^Scribe/ }));

  expect(await screen.findByText("OpenAI · gpt-9")).toBeDefined();
  expect(screen.queryByText("On this PC")).toBeNull();
  expect(screen.queryByText("Runs")).toBeNull();
});
