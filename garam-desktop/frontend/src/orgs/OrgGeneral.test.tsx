import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { InSettings } from "../settings/InSettings";
import { OrgGeneral } from "./OrgGeneral";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const ORG = {
  id: "o1",
  name: "Old name",
  joinedAt: "2026-12-11T10:00:00Z",
  registered: [],
};

function show(
  denied: string[],
  over: Parameters<typeof stubCore>[0] = {},
  changed = () => {},
) {
  const core = stubCore({
    orgProfile: async () => ({ name: "Garam", errands: false }),
    checkPermissions: async (_org, checks) =>
      checks.map((check) => ({
        ...check,
        decision: denied.includes(check.action) ? "deny" : "allow",
      })),
    ...over,
  });
  render(
    <InSettings>
      <OrgGeneral core={core} org={ORG} changed={changed} />
    </InSettings>,
  );
  return core;
}

const change = () => screen.queryByRole("button", { name: "Change" });
const errands = () =>
  screen.queryByRole("switch", { name: "Give my bot organization tasks" });
const deletion = () =>
  screen.queryByRole("region", { name: "Delete organization" });

test("an administrator renames the organization, and this PC hears of it", async () => {
  const renameOrganization = vi.fn(async () => {});
  const changed = vi.fn();
  show([], { renameOrganization }, changed);

  expect(await screen.findByText("Garam")).toBeDefined();
  fireEvent.click(await screen.findByRole("button", { name: "Change" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Name" }), {
    target: { value: "Garam Labs" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(await screen.findByRole("button", { name: "Change" })).toBeDefined();
  expect(renameOrganization).toHaveBeenCalledWith("o1", "Garam Labs");
  expect(changed).toHaveBeenCalled();
});

test("an administrator switches whether members give their bots tasks", async () => {
  const setErrands = vi.fn(async () => {});
  show([], { setErrands });

  fireEvent.click(
    await screen.findByRole("switch", {
      name: "Give my bot organization tasks",
    }),
  );

  expect(setErrands).toHaveBeenCalledWith("o1", true);
});

test("deleting the organization is done on garam.sh", async () => {
  const openLink = vi.fn();
  show([], { web: async () => "https://garam.sh", openLink });

  await screen.findByRole("button", { name: "Change" });
  fireEvent.click(
    within(deletion() as HTMLElement).getByRole("button", {
      name: "Delete Garam on garam.sh",
    }),
  );

  await vi.waitFor(() =>
    expect(openLink).toHaveBeenCalledWith(
      "https://garam.sh/console/orgs/o1/settings",
    ),
  );
});

test("who may not change the organization is offered no rename and no switch", async () => {
  show(["iam:org.update"]);

  await screen.findByRole("region", { name: "Delete organization" });
  expect(await screen.findByText("Garam")).toBeDefined();
  expect(change()).toBeNull();
  expect(errands()).toBeNull();
});

test("who may not delete the organization is offered no deleting", async () => {
  show(["iam:org.delete"]);

  await screen.findByRole("button", { name: "Change" });
  expect(deletion()).toBeNull();
});

test("nothing is offered before garam says what the person may do", async () => {
  show([], { checkPermissions: () => new Promise(() => {}) });

  expect(await screen.findByText("Garam")).toBeDefined();
  expect(change()).toBeNull();
  expect(errands()).toBeNull();
  expect(deletion()).toBeNull();
});

test("a check garam did not answer leaves the changes to the platform", async () => {
  show([], {
    checkPermissions: async () => {
      throw new Error("offline");
    },
  });

  expect(await screen.findByRole("button", { name: "Change" })).toBeDefined();
  expect(deletion()).not.toBeNull();
});

test("an organization that gives no errands draws no switch", async () => {
  show([], { orgProfile: async () => ({ name: "Garam", errands: null }) });

  await screen.findByRole("button", { name: "Change" });
  expect(await screen.findByText("Garam")).toBeDefined();
  expect(errands()).toBeNull();
});
