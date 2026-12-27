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
  choices: null,
  link: null,
  text: "",
  resource: "",
  documentRule: null,
  updatedAt: null,
  updatedBy: "",
  ...over,
});

// A core that denies the actions named and answers the rest nothing.
const coreOf = (
  over: Partial<RulesCore> = {},
  no: string[] = [],
): RulesCore => ({
  ...stubAdministration,
  // A space with no document.
  coworkSpace: () =>
    ({
      pages: { list: async () => ({ pages: [], folders: true }) },
      children: async () => [],
    }) as unknown as ReturnType<RulesCore["coworkSpace"]>,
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
            {
              version: 1,
              createdBy: "a/user/u9",
              body: link("worker"),
              createdAt: null,
            },
            {
              version: 2,
              createdBy: "a/user/u9",
              body: link("auditor"),
              createdAt: null,
            },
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
        actions: ["a", "b"],
        resource: { type: "org", grn: "r" },
      },
    );

    expect(tryRule).toHaveBeenCalledOnce();
    expect(tryRule).toHaveBeenCalledWith(
      "acme",
      expect.objectContaining({
        kind: "guardrail",
        policy: "",
        actions: ["a", "b"],
        context: {},
      }),
    );
  });

  test("answers a trial where the list of rules cannot be read", async () => {
    const asked = await port(
      coreOf({
        policies: async () => {
          throw new Error("unreachable");
        },
        tryRule: async () => ({
          status: "ok",
          problems: null,
          results: [
            {
              action: "a",
              needs: null,
              now: "allow",
              applied: "",
              forOwner: null,
              rules: [{ id: "r1", name: "Members may read" }],
            },
          ],
        }),
      }),
    ).ask(
      "acme",
      { effect: "allow", text: "permit;" },
      {
        subject: { type: "user", grn: "s" },
        actions: ["a"],
        resource: { type: "org", grn: "r" },
      },
    );

    expect(asked).toMatchObject({
      status: "ok",
      results: [
        {
          now: "allow",
          rules: [{ id: "r1", name: "said permissions.link.name.automatic" }],
        },
      ],
    });
  });

  test("calls the rules a decision rests on as the list does", async () => {
    const answer = (action: string, rules: { id: string; name: string }[]) => ({
      action,
      needs: null,
      now: "allow",
      applied: "",
      forOwner: null,
      rules,
    });

    const asked = await port(
      coreOf({
        policies: async () => [
          policy({ id: "r1" }),
          policy({
            id: "r2",
            name: "document default view",
            managedBy: "documents",
          }),
        ],
        tryRule: async () => ({
          status: "ok",
          problems: null,
          results: [
            answer("a", [
              { id: "r1", name: "Members may read" },
              { id: "r2", name: "document default view" },
              { id: "system.cedar", name: "" },
            ]),
            { ...answer("b", []), rules: null },
          ],
        }),
      }),
    ).ask(
      "acme",
      { effect: "allow", text: "permit;" },
      {
        subject: { type: "user", grn: "s" },
        actions: ["a", "b"],
        resource: { type: "org", grn: "r" },
      },
    );

    expect(asked).toMatchObject({
      results: [
        {
          rules: [
            { id: "r1", name: "Members may read" },
            { name: "said permissions.link.name.memberDefault" },
            { name: "said permissions.link.name.automatic" },
          ],
        },
        { rules: undefined },
      ],
    });
  });

  test("says in the list what a rule covers and when it changed", async () => {
    const listed = await port(
      coreOf({
        policies: async () => [
          policy({
            name: "document listed only",
            managedBy: "documents",
            resource: "grn:root/iam/org/acme/document/d1",
            updatedAt: "2026-12-13T09:00:00Z",
            updatedBy: "grn:root/iam/user/gone",
            documentRule: {
              kind: "listed-only",
              principals: [],
              actions: ["document.read"],
            },
          }),
        ],
        coworkSpace: () =>
          ({
            pages: {
              list: async () => ({
                pages: [{ id: "d1", title: "Plan", sheet: {} }],
                folders: true,
              }),
            },
            children: async () => [],
          }) as unknown as ReturnType<RulesCore["coworkSpace"]>,
      }),
    ).rules("acme");

    expect(listed.items[0]).toMatchObject({
      name: "said permissions.link.name.listedOf",
      says: { kind: "role", over: "Plan" },
      changed: { by: "said cowork.ui.formerMember" },
    });
  });

  test("reads what was done to a rule, newest first as told", async () => {
    const record = (id: number, outcome: string, kind = "write") => ({
      id,
      action: "",
      subject: "grn:root/iam/user/u1",
      resource: "",
      outcome,
      kind,
      count: 1,
      lastAt: "2026-12-13T09:00:00Z",
      firstAt: "2026-12-13T09:00:00Z",
      versionFrom: 1,
      versionTo: 2,
      nameFrom: "",
      nameTo: "",
    });
    const history = await port(
      coreOf({
        ruleHistory: async () => ({
          records: [
            record(3, "rolled-back"),
            record(2, "allow", "decision"),
            record(1, "created"),
          ],
          next: "",
        }),
      }),
    ).history!("acme", "r1");

    expect(history?.items.map((one) => one.did)).toEqual([
      { kind: "used", version: 2, from: 1 },
      { kind: "created" },
    ]);
    expect(history?.next).toBeUndefined();
  });

  test("has no history for one who may not read the audit", async () => {
    const ruleHistory = vi.fn(stubAdministration.ruleHistory);

    const history = await port(coreOf({ ruleHistory }, ["iam:audit.read"]))
      .history!("acme", "r1");

    expect(history).toBeNull();
    expect(ruleHistory).not.toHaveBeenCalled();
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
