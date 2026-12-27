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

function open(
  answer: TrialOutcome = {
    status: "ok",
    problems: [],
    needs: [],
    now: "deny",
    applied: "allow",
  },
) {
  const ask = vi.fn<(question: TrialQuestion) => Promise<TrialOutcome>>(
    async () => answer,
  );
  render(
    <PermissionsProvider env={env}>
      <Trial text="permit" names={names} ask={ask} />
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
  test("adds a row for each permission asked, today and applied", async () => {
    const user = userEvent.setup();
    const { ask } = open();

    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));
    await user.selectOptions(
      screen.getByRole("combobox", { name: "rules.try.permission" }),
      "iam:org.update",
    );
    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));

    expect(ask).toHaveBeenCalledTimes(2);
    expect(rows()).toEqual([
      "iam:org.readrules.blockrules.try.allow",
      "iam:org.updaterules.blockrules.try.allow",
    ]);
  });

  test("says why there is no answer", async () => {
    const user = userEvent.setup();
    open({ status: "busy" });

    await user.click(screen.getByRole("button", { name: "rules.try.ask" }));

    expect(screen.getByText("rules.try.busy")).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });
});
