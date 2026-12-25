import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { OrgAdmin } from "./OrgAdmin";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const acme = { id: "o1", name: "Acme" };

const SECTIONS = { permissions: "settings", computers: "bots" } as const;

function show(
  section: keyof typeof SECTIONS,
  role: string,
  over: Parameters<typeof stubCore>[0] = {},
) {
  const core = stubCore({ organizationRole: async () => role, ...over });
  render(
    <OrgAdmin
      core={core}
      org={{ ...acme, joinedAt: "2026-12-11T10:00:00Z", registered: [] }}
      role={role}
      section={SECTIONS[section]}
      show={() => {}}
      orgBots={() => {}}
      changed={() => {}}
      review={() => {}}
    />,
  );
  return core;
}

test("Permissions lists the rules and what the person may do, asked of the organization", async () => {
  const checkPermissions = vi.fn(async (_org: string, checks) =>
    checks.map((check: { action: string }) => ({
      ...check,
      resourceType: "",
      resource: "",
      decision: check.action === "iam:org.invite" ? "allow" : "deny",
    })),
  );
  show("permissions", "admin", {
    policies: async () => [
      {
        id: "p1",
        name: "Admins",
        kind: "permit",
        status: "active",
        version: 3,
      },
      {
        id: "p2",
        name: "Freeze",
        kind: "guardrail",
        status: "draft",
        version: 1,
      },
    ],
    checkPermissions,
  });

  const rules = await screen.findByRole("region", { name: "Permission rules" });
  expect(await within(rules).findByText("Admins")).toBeDefined();
  expect(within(rules).getByText("Permit · version 3")).toBeDefined();
  expect(within(rules).getByText("In force")).toBeDefined();
  expect(within(rules).getByText("Guardrail · version 1")).toBeDefined();
  expect(within(rules).getByText("Draft")).toBeDefined();
  const may = await screen.findByRole("region", {
    name: "What you may do here",
  });
  const row = (name: string) =>
    within(may).getByText(name).closest("li") as HTMLElement;
  expect(within(row("Invite people")).getByText("Allowed")).toBeDefined();
  expect(within(row("Create bots")).getByText("Not allowed")).toBeDefined();
  expect(checkPermissions).toHaveBeenCalledWith("o1", expect.any(Array));
});

test("Permissions says what could not be read and says so of a rule-less organization", async () => {
  show("permissions", "owner", {
    policies: async () => {
      throw new Error("not yours to read");
    },
  });

  expect(
    (await screen.findAllByRole("alert")).map((one) => one.textContent),
  ).toEqual(["Couldn’t read the permission rules: not yours to read"]);
});

test("Permissions without a rule says the organization has none", async () => {
  show("permissions", "admin");

  expect(
    await screen.findByText("The organization has no permission rules."),
  ).toBeDefined();
});

test("Permissions reads again when asked", async () => {
  const policies = vi.fn(async () => []);
  show("permissions", "admin", { policies });
  await screen.findByText("The organization has no permission rules.");

  fireEvent.click(screen.getByRole("button", { name: "Reload" }));

  await vi.waitFor(() => expect(policies).toHaveBeenCalledTimes(2));
});

test("Computers lists the clusters and the bots with how they stand", async () => {
  const computers = vi.fn(async () => ({
    clusters: [
      {
        id: "k1",
        name: "Main",
        description: "the main cluster",
        manager: "",
        controlled: true,
        createdAt: "2026-12-01T10:00:00Z",
      },
    ],
    bots: [
      {
        id: "a1",
        name: "Ada",
        provisioning: "ready",
        runtime: "connected",
        since: "2026-12-11T10:00:00Z",
      },
      {
        id: "a2",
        name: "",
        provisioning: "failed",
        runtime: "unknown",
        since: "2026-12-11T10:00:00Z",
      },
    ],
  }));
  show("computers", "admin", { computers });

  const clusters = await screen.findByRole("region", { name: "Clusters" });
  expect(within(clusters).getByText("Main")).toBeDefined();
  expect(within(clusters).getByText("the main cluster")).toBeDefined();
  expect(within(clusters).getByText("Control address set")).toBeDefined();
  const bots = screen.getByRole("region", { name: "Bots" });
  expect(within(bots).getByText("Ready · Connected")).toBeDefined();
  expect(within(bots).getByText("a2")).toBeDefined();
  expect(within(bots).getByText("Setup failed · No report yet")).toBeDefined();
  expect(computers).toHaveBeenCalledWith("o1");
});

test("Computers says so where the organization holds none, and what failed", async () => {
  show("computers", "admin");
  expect(
    await screen.findByText(
      "No cluster yet. Register one under Bot clusters in the organization’s Connectors on garam.sh.",
    ),
  ).toBeDefined();
  expect(screen.getByText("The organization has no bot.")).toBeDefined();
  cleanup();

  show("computers", "admin", {
    computers: async () => {
      throw new Error("refused");
    },
  });
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the computers: refused",
  );
});

test("Admin opens the sections an administrator manages", async () => {
  const core = stubCore({ organizationRole: async () => "admin" });
  render(
    <OrgAdmin
      core={core}
      org={{ ...acme, joinedAt: "2026-12-11T10:00:00Z", registered: [] }}
      role="admin"
      section="overview"
      show={() => {}}
      orgBots={() => {}}
      changed={() => {}}
      review={() => {}}
    />,
  );

  expect(
    await screen.findByRole("heading", { level: 1, name: "Overview" }),
  ).toBeDefined();
  expect(screen.getByRole("button", { name: "Invite a member" })).toBeDefined();
  expect(screen.getByRole("button", { name: /^People/ })).toBeDefined();
  // No bot is here, so the card says so by its 0 alone.
  await screen.findByRole("button", { name: /^Bots0$/ });
  expect(screen.queryByText("0 on this PC")).toBeNull();
  // Nothing waits and nothing happened, so neither part shows.
  expect(screen.queryByText("Needs you")).toBeNull();
  expect(screen.queryByText("Recent")).toBeNull();
});
