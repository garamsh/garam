import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { RuleEditor } from "../editor";
import { type PermissionsEnv, PermissionsProvider } from "../env";
import type { CheckOutcome, EditorNames, PolicyDraft } from "../model";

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
  actions: ["iam:document.read", "iam:document.write"],
  catalogue: [],
};

const check = vi.fn(
  async (_: string, draft: PolicyDraft): Promise<CheckOutcome> => ({
    status: "ok",
    problems: [],
    text: "text" in draft ? draft.text : "written",
    choices: "choices" in draft ? draft.choices : undefined,
  }),
);

const open = (props: Partial<Parameters<typeof RuleEditor>[0]> = {}) => {
  const onSave = vi.fn();
  render(
    <PermissionsProvider env={env}>
      <RuleEditor
        ask={vi.fn()}
        names={names}
        check={check}
        onSave={onSave}
        onCancel={() => {}}
        {...props}
      />
    </PermissionsProvider>,
  );
  return { onSave };
};

describe("the rule editor", () => {
  test("offers the effect when a rule is made", () => {
    open();

    expect(screen.getAllByRole("radio")).toHaveLength(2);
    expect(screen.getByText("rules.actions")).toBeTruthy();
  });

  test("calls the permissions what is to be blocked for a block", async () => {
    const user = userEvent.setup();
    open();

    await user.click(screen.getByRole("radio", { name: /rules.block/ }));

    expect(screen.getByText("rules.actions.block")).toBeTruthy();
  });

  test("shows the effect and name of a saved rule without changing them", () => {
    open({ rule: { name: "old", effect: "block", text: "forbid" } });

    expect(screen.queryByRole("radio")).toBeNull();
    expect(
      screen.queryByRole("textbox", { name: "rules.edit.name" }),
    ).toBeNull();
    expect(screen.getByText("old")).toBeTruthy();
  });

  test("saves a saved rule under the name written, where the app renames", async () => {
    const user = userEvent.setup();
    const { onSave } = open({
      rule: { name: "old", effect: "block", text: "forbid" },
      renamable: true,
    });
    const field = screen.getByRole("textbox", { name: "rules.edit.name" });

    await user.clear(field);
    await user.type(field, "new");
    const save = screen.getByRole("button", { name: "rules.save" });
    await waitFor(() => expect(save).toHaveProperty("disabled", false));
    await user.click(save);

    expect(onSave).toHaveBeenCalledWith({
      name: "new",
      effect: "block",
      text: "forbid",
    });
  });

  test("says which version a save makes", () => {
    open({ rule: { name: "old", effect: "block", text: "forbid" }, next: 3 });

    expect(
      screen.getByRole("button", { name: "rules.save.version 3" }),
    ).toBeTruthy();
  });

  test("opens the permissions on the first kind the rule names", async () => {
    open({
      names: { ...names, actions: ["iam:document.read", "iam:bot.read"] },
      rule: { name: "old", effect: "block", text: "forbid" },
      check: async () => ({
        status: "ok",
        problems: [],
        text: "forbid",
        choices: { who: [], actions: ["iam:bot.read"], where: [], when: [] },
      }),
    });

    expect(
      await screen.findByRole("checkbox", { name: "iam:bot.read" }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("checkbox", { name: "iam:document.read" }),
    ).toBeNull();
  });

  test("saves nothing while a list or the name is empty", async () => {
    const user = userEvent.setup();
    const { onSave } = open();

    await user.click(screen.getByRole("button", { name: "rules.save" }));

    expect(onSave).not.toHaveBeenCalled();
    expect(screen.getAllByText("rules.pickOne").length).toBeGreaterThan(1);
  });

  test("writes the choices again when the effect is changed", async () => {
    const user = userEvent.setup();
    open();

    await user.click(
      screen.getByRole("button", { name: "rules.add rules.who" }),
    );
    await user.click(screen.getByRole("option", { name: "Sam" }));
    await user.keyboard("{Escape}");
    await user.click(
      screen.getByRole("checkbox", { name: "iam:document.read" }),
    );
    await waitFor(
      () => expect(screen.getByText("rules.code.fine")).toBeTruthy(),
      { timeout: 3000 },
    );
    await user.click(screen.getByRole("radio", { name: /rules.block/ }));

    await waitFor(
      () => {
        const [kind, draft] = check.mock.calls.at(-1) ?? [];
        expect(kind).toBe("guardrail");
        expect(draft).toHaveProperty("choices");
      },
      { timeout: 3000 },
    );
  });
});
