import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Computers } from "./Computers";
import { Permissions } from "./Permissions";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

function show(
  section: "permissions" | "computers",
  role: string,
  over: Parameters<typeof stubCore>[0] = {},
) {
  const core = stubCore({ organizationRole: async () => role, ...over });
  render(
    section === "permissions" ? (
      <Permissions core={core} org="o1" />
    ) : (
      <Computers core={core} org="o1" />
    ),
  );
  return core;
}

const listed = (id: string, name: string, over: object = {}) => ({
  id,
  name,
  kind: "permit",
  status: "active",
  version: 1,
  managedBy: "",
  choices: null,
  link: null,
  text: "",
  resource: "",
  documentRule: null,
  updatedAt: null,
  updatedBy: "",
  ...over,
});

test("Permissions lists each rule with its effect and state", async () => {
  show("permissions", "admin", {
    policies: async () => [
      listed("p1", "Admins"),
      listed("p2", "Freeze", { kind: "guardrail", status: "draft" }),
    ],
  });

  const admins = (await screen.findByText("Admins")).closest("tr");
  const freeze = screen.getByText("Freeze").closest("tr");
  // A phone says the effect and the state again beside the name.
  expect(within(admins!).getAllByText("Allow").length).toBeGreaterThan(0);
  expect(within(admins!).queryByText("Draft")).toBeNull();
  expect(within(freeze!).getAllByText("Block").length).toBeGreaterThan(0);
  expect(within(freeze!).getAllByText("Draft").length).toBeGreaterThan(0);
});

test("Permissions says what could not be read and reads again when asked", async () => {
  const policies = vi.fn(async (): Promise<never> => {
    throw new Error("not yours to read");
  });
  show("permissions", "owner", { policies });

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Could not load. not yours to read",
  );
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  await vi.waitFor(() => expect(policies).toHaveBeenCalledTimes(2));
});

test("Permissions without a rule says there are none", async () => {
  show("permissions", "admin");

  expect(await screen.findByText("No rules")).toBeDefined();
});

test("Computers lists the clusters with how they stand, and no bot", async () => {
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

  const clusters = await screen.findByRole("region", {
    name: "Bot clusters",
  });
  expect(await within(clusters).findByText("Main")).toBeDefined();
  expect(within(clusters).getByText(/^the main cluster, /)).toBeDefined();
  // The bots are the Teams screen's.
  expect(screen.queryByText("Ada")).toBeNull();
  expect(computers).toHaveBeenCalledWith("o1");
});

test("Computers says so where the organization holds none, and what failed", async () => {
  show("computers", "admin");
  expect(
    await screen.findByText(
      "No cluster yet. Register one under Bot clusters in the organization’s Connectors on garam.sh.",
    ),
  ).toBeDefined();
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
