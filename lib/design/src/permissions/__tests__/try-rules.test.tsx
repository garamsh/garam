import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type PermissionsEnv, PermissionsProvider } from "../env";
import type { PermissionsPort, Rule } from "../port";
import { TryRules } from "../try-rules";

afterEach(cleanup);

const env: PermissionsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  label: (_, id) => id,
  why: (error) => (error as Error).message,
};

const rule = (id: string, draft: boolean): Rule => ({
  id,
  name: id,
  effect: "block",
  draft,
  removable: true,
});

function open(items: Rule[], create?: () => void) {
  const port: PermissionsPort = {
    rules: async () => ({ items, mayCreate: true }),
    rule: async (_, id) => ({
      rule: rule(id, true),
      current: 1,
      versions: [
        {
          version: 1,
          author: "Sam",
          body: { kind: "text", text: `text of ${id}` },
        },
      ],
      names: {
        org: { grn: "org", name: "Acme" },
        members: [{ grn: "u1", name: "Sam" }],
        teams: [],
        bots: [],
        projects: [],
        installations: [],
        operators: [],
        clusters: [],
        actions: ["iam:org.read"],
        catalogue: [
          {
            name: "iam:org.read",
            principals: ["Iam::User"],
            resources: ["Iam::Org"],
          },
        ],
      },
      mayWrite: true,
    }),
    names: vi.fn(),
    ask: vi.fn(async () => ({ status: "failed" as const })),
    activate: vi.fn(),
    use: vi.fn(),
    remove: vi.fn(),
  };
  render(
    <PermissionsProvider env={env}>
      <TryRules
        port={port}
        org={`org-${Math.random()}`}
        onTab={() => {}}
        create={create}
      />
    </PermissionsProvider>,
  );
  return { port };
}

describe("trying a draft", () => {
  test("asks of the draft picked, as the rule it is", async () => {
    const user = userEvent.setup();
    const { port } = open([
      rule("used", false),
      rule("a", true),
      rule("b", true),
    ]);

    await user.selectOptions(
      await screen.findByRole("combobox", { name: "rules.try.draft" }),
      "b",
    );
    expect(screen.queryByRole("option", { name: "used" })).toBeNull();
    await user.click(
      await screen.findByRole("button", { name: "rules.try.ask" }),
    );

    expect(port.ask).toHaveBeenCalledWith(
      expect.any(String),
      { rule: "b", effect: "block", text: "text of b" },
      expect.objectContaining({ actions: ["iam:org.read"] }),
    );
  });

  test("offers the creation where the rules allow it", async () => {
    const create = vi.fn();
    open([rule("a", true)], create);
    const user = userEvent.setup();

    await user.click(await screen.findByRole("button", { name: "rules.new" }));

    expect(create).toHaveBeenCalled();
  });

  test("says that there is no draft to try", async () => {
    open([rule("used", false)]);

    expect(await screen.findByText("rules.try.noDraft")).toBeTruthy();
  });
});
