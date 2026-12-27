import { describe, expect, test, vi } from "vitest";

import { checkRule, mayCreate, rulesPort, type RulesCore } from "./rulesPort";
import { stubAdministration } from "../testing/stubAdministration";

const policy = (over: object = {}) => ({
  id: "r1",
  name: "Members may read",
  kind: "permit",
  version: 1,
  status: "active",
  managedBy: "",
  ...over,
});

// A core that denies the actions named and answers the rest nothing.
const coreOf = (
  over: Partial<RulesCore> = {},
  no: string[] = [],
): RulesCore => ({
  ...stubAdministration,
  policies: async () => [],
  checkPermissions: async (_org, checks) =>
    checks.map((check) => ({
      ...check,
      decision: no.includes(check.action) ? "deny" : "unknown",
    })),
  ...over,
});

const port = (core: RulesCore) => rulesPort(core, (word) => `said ${word}`);

describe("this app's permissions port", () => {
  test("removes only what a person wrote and may remove", async () => {
    const listed = await port(
      coreOf(
        {
          policies: async () => [
            policy(),
            policy({ id: "r2", managedBy: "members" }),
            policy({ id: "r3", kind: "role-link" }),
          ],
        },
        ["iam:policy.detach"],
      ),
    ).rules("acme");

    expect(listed.items.map((rule) => [rule.id, rule.removable])).toEqual([
      ["r1", true],
      ["r2", false],
      ["r3", false],
    ]);
    expect(listed.items[1].origin).toBe("members");
  });

  test("offers each effect the person is not denied creating", async () => {
    expect(await mayCreate(coreOf({}, ["iam:permit.write"]), "acme")).toEqual({
      allow: false,
      block: true,
    });
  });

  test("says a role link by its names, and an unknown role as it is", async () => {
    const link = (role: string) => ({
      kind: "role-link",
      text: "",
      roleLink: {
        role,
        scope: "",
        principal: "grn:acme/iam/user/u1",
        resource: "grn:acme/iam/org/acme",
      },
    });
    const read = await port(
      coreOf({
        rule: async () => ({
          policy: policy({ kind: "role-link", version: 2 }),
          versions: [
            { version: 1, createdBy: "a/user/u9", body: link("worker") },
            { version: 2, createdBy: "a/user/u9", body: link("auditor") },
          ],
        }),
      }),
    ).rule("acme", "r1");

    expect(read.versions.map((one) => one.body)).toEqual([
      {
        kind: "role",
        role: "said permissions.link.role.worker",
        subject: "u1",
        over: "acme",
      },
      { kind: "role", role: "auditor", subject: "u1", over: "acme" },
    ]);
    expect(read.versions[0].author).toBe("u9");
  });

  test("asks about the text of the effect being written", async () => {
    const tryRule = vi.fn(stubAdministration.tryRule);

    await port(coreOf({ tryRule })).ask(
      "acme",
      { effect: "block", text: "forbid;" },
      {
        subject: { type: "user", grn: "s" },
        actions: ["a"],
        resource: { type: "org", grn: "r" },
      },
    );

    expect(tryRule).toHaveBeenCalledWith(
      "acme",
      expect.objectContaining({ kind: "guardrail", policy: "", context: {} }),
    );
  });

  test("tells a check that must wait from one that failed", async () => {
    const answered = (status: string) =>
      checkRule(
        coreOf({
          checkRule: async () => ({
            status,
            problems: [],
            choices: null,
            text: null,
          }),
        }),
        "acme",
        "permit",
        { text: "permit;" },
      );

    expect(await answered("busy")).toEqual({ status: "busy" });
    expect(await answered("nothing")).toEqual({ status: "failed" });
  });
});
