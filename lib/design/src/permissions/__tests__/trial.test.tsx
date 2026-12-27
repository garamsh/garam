import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type PermissionsEnv, PermissionsProvider } from "../env";
import type { EditorNames } from "../model";
import { Trial, type TrialOutcome, type TrialQuestion } from "../trial";

afterEach(cleanup);

const env: PermissionsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  label: (_, id) => id,
  why: (error) => (error as Error).message,
};

const names: EditorNames = {
  org: { grn: "org", name: "Acme" },
  members: [{ grn: "u1", name: "Sam" }],
  teams: [],
  bots: [],
  projects: [],
  installations: [],
  operators: [],
  clusters: [],
  actions: ["iam:org.read", "iam:org.update"],
  catalogue: ["iam:org.read", "iam:org.update"].map((name) => ({
    name,
    principals: ["Iam::User"],
    resources: ["Iam::Org"],
  })),
};

const both: TrialOutcome = {
  status: "ok",
  problems: [],
  results: [
    {
      action: "iam:org.read",
      needs: [],
      now: "deny",
      applied: "allow",
      rules: [],
    },
    {
      action: "iam:org.update",
      needs: [],
      now: "allow",
      applied: "allow",
      rules: [{ id: "p1", name: "Owners" }],
    },
  ],
};

function open(
  answer: TrialOutcome = {
    status: "ok",
    problems: [],
    results: [
      { action: "iam:org.read", needs: [], now: "deny", applied: "allow" },
    ],
  },
  props: { draft?: string; open?: (rule: string) => void } = {},
) {
  const ask = vi.fn<(question: TrialQuestion) => Promise<TrialOutcome>>(
    async () => answer,
  );
  render(
    <PermissionsProvider env={env}>
      <Trial text="permit" names={names} ask={ask} {...props} />
    </PermissionsProvider>,
  );
  return { ask };
}

const rows = () =>
  within(screen.getByRole("table"))
    .getAllByRole("row")
    .slice(1)
    .map((row) => row.textContent);

describe("trying a rule", () => {
  test("asks every permission picked in one question", async () => {
    const user = userEvent.setup();
    const { ask } = open(both);

    await user.selectOptions(
      screen.getByRole("combobox", { name: "rules.try.add" }),
      "iam:org.update",
    );
    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));

    expect(ask).toHaveBeenCalledOnce();
    expect(ask.mock.calls[0]![0].actions).toEqual([
      "iam:org.read",
      "iam:org.update",
    ]);
    expect(rows()).toEqual([
      "iam:org.readrules.blockrules.try.allowrules.try.noRule",
      "iam:org.updaterules.try.allowrules.try.allowOwners",
    ]);
  });

  test("asks nothing once every permission is taken off", async () => {
    const user = userEvent.setup();
    const { ask } = open();

    await user.click(
      screen.getByRole("button", { name: "rules.try.remove iam:org.read" }),
    );
    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));

    expect(ask).not.toHaveBeenCalled();
  });

  test("names the draft where it changes the answer, and opens a rule", async () => {
    const user = userEvent.setup();
    const opened = vi.fn();
    open(both, { draft: "Mail", open: opened });

    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));
    await user.click(screen.getByRole("button", { name: "Owners" }));

    expect(rows()[0]).toContain("Mailrules.draft");
    expect(opened).toHaveBeenCalledWith("p1");
  });

  test("counts the permissions, not the rows an owner adds", async () => {
    const user = userEvent.setup();
    open({
      status: "ok",
      problems: [],
      results: [
        {
          action: "iam:org.read",
          needs: [],
          now: "deny",
          applied: "deny",
          forOwner: { now: "allow", applied: "allow" },
        },
      ],
    });

    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));

    expect(rows()).toHaveLength(2);
    expect(screen.getByText("rules.try.count 1")).toBeTruthy();
  });

  test("says why there is no answer", async () => {
    const user = userEvent.setup();
    open({ status: "busy" });

    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));

    expect(screen.getByText("rules.try.busy")).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });
});
