import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type PermissionsEnv, PermissionsProvider } from "../env";
import { RuleList } from "../list";
import type { EditorNames } from "../model";
import type { PermissionsPort, Rule } from "../port";

afterEach(cleanup);

const ORG = "grn:root/iam/org/acme";
const NAMES: EditorNames = {
  org: { grn: ORG, name: "Acme" },
  members: [],
  teams: [],
  bots: [],
  projects: [],
  installations: [],
  operators: [],
  clusters: [],
  actions: [],
  catalogue: [],
};

const env: PermissionsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  label: (_, id) => id,
  why: (error) => (error as Error).message,
};

const rule = (id: string, of: Partial<Rule> = {}): Rule => ({
  id,
  name: id,
  effect: "allow",
  draft: false,
  removable: true,
  ...of,
});

function open(
  items: Rule[],
  remove = vi.fn<PermissionsPort["remove"]>(async () => {}),
  said?: EditorNames,
) {
  const port: PermissionsPort = {
    rules: async () => ({ items, mayCreate: true, names: said }),
    rule: vi.fn(),
    names: vi.fn(),
    ask: vi.fn(),
    activate: vi.fn(),
    use: vi.fn(),
    remove,
  };
  const show = vi.fn();
  render(
    <PermissionsProvider env={env}>
      <RuleList
        port={port}
        org={`org-${Math.random()}`}
        onTab={() => {}}
        show={show}
        create={() => {}}
      />
    </PermissionsProvider>,
  );
  return { remove, show };
}

const names = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("button")[0].textContent);

describe("the permission rules", () => {
  test("open on a computer whose language Intl does not take", async () => {
    vi.spyOn(navigator, "language", "get").mockReturnValue("c");

    open([rule("alpha", { changed: { at: "2026-01-02T03:04:00Z" } })]);

    expect(await screen.findByText("alpha")).toBeTruthy();
    vi.restoreAllMocks();
  });

  test("a press anywhere on a row opens that row's rule", async () => {
    const user = userEvent.setup();
    const { show } = open([rule("alpha"), rule("beta")]);

    const row = (await screen.findByText("alpha")).closest("tr")!;
    await user.click(within(row).getByText("rules.allow"));

    expect(show.mock.calls).toEqual([["alpha"]]);
  });

  test("a rule written for something else cannot be selected", async () => {
    open([
      rule("mine"),
      rule("shared", { origin: "documents", removable: false }),
    ]);

    expect(
      await screen.findByRole("checkbox", { name: "rules.select mine" }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("checkbox", { name: "rules.select shared" }),
    ).toBeNull();
  });

  test("an origin not known here reads as written for something else", async () => {
    open([rule("one", { origin: "tomorrow", removable: false })]);

    expect(await screen.findByText("rules.origin.auto")).toBeTruthy();
  });

  test("says by name what could not be deleted, and tries it again", async () => {
    const user = userEvent.setup();
    const remove = vi.fn(async (_org: string, id: string) => {
      if (id === "stuck") throw new Error("no");
    });
    open([rule("gone"), rule("stuck")], remove);

    await user.click(
      await screen.findByRole("checkbox", { name: "rules.selectAll" }),
    );
    await user.click(screen.getByRole("button", { name: "rules.delete" }));
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "rules.delete",
      }),
    );

    expect((await screen.findByRole("alert")).textContent).toContain(
      "rules.delete.partial 2 1 stuck",
    );
    await user.click(screen.getByRole("button", { name: "rules.retry" }));
    expect(remove.mock.calls.map((call) => call[1])).toEqual([
      "gone",
      "stuck",
      "stuck",
    ]);
  });

  test("deletes nothing a search has hidden", async () => {
    const user = userEvent.setup();
    const { remove } = open([rule("alpha"), rule("beta")]);

    await user.click(
      await screen.findByRole("checkbox", { name: "rules.selectAll" }),
    );
    await user.type(screen.getByRole("searchbox"), "alp");
    await user.click(screen.getByRole("button", { name: "rules.delete" }));
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "rules.delete",
      }),
    );

    expect(remove.mock.calls).toHaveLength(1);
  });

  test("searches who a rule is about and what they may do", async () => {
    const user = userEvent.setup();
    open(
      [
        rule("one", {
          says: { kind: "role", subject: "Ada", role: "Admin", over: "Acme" },
        }),
        rule("two", {
          says: {
            kind: "choices",
            choices: {
              who: [],
              actions: ["read", "write", "delete"],
              where: [],
              when: [],
            },
          },
        }),
      ],
      undefined,
      NAMES,
    );
    const search = await screen.findByRole("searchbox", {
      name: "rules.search",
    });

    await user.type(search, "ada");
    expect(names()).toEqual(["one"]);
    // An action the cell only counts is found too.
    await user.clear(search);
    await user.type(search, "delete");
    expect(names()).toEqual(["two"]);
  });

  test("says a rule's choices, and the whole organization as such", async () => {
    open(
      [
        rule("one", {
          says: {
            kind: "choices",
            choices: {
              who: [],
              actions: ["read", "write", "delete"],
              where: [{ entity: { type: "Iam::Org", grn: ORG } }],
              when: [],
            },
          },
        }),
        rule("two", { says: { kind: "code" } }),
      ],
      undefined,
      NAMES,
    );

    const [, one, two] = await screen.findAllByRole("row");
    expect(one.textContent).toContain("rules.anyone");
    expect(one.textContent).toContain("rules.more read 2");
    expect(one.textContent).toContain("rules.whole Acme");
    expect(two.textContent).toContain("rules.view.codeRule");
  });

  test("says a kind alone as every one of it", async () => {
    open(
      [
        rule("one", {
          says: {
            kind: "choices",
            choices: {
              who: [{ kind: "Iam::Bot" }],
              actions: [],
              where: [],
              when: [],
            },
          },
        }),
      ],
      undefined,
      NAMES,
    );

    const [, one] = await screen.findAllByRole("row");
    expect(one.textContent).toContain("rules.every Iam::Bot");
  });

  test("has no column of who where the app is not told", async () => {
    open([rule("one")]);
    await screen.findByRole("button", { name: "one" });

    expect(screen.queryByRole("button", { name: "rules.who" })).toBeNull();
  });

  test("sorts by name, and the other way on a second press", async () => {
    const user = userEvent.setup();
    open([rule("beta"), rule("alpha")]);

    await screen.findByRole("button", { name: "alpha" });
    expect(names()).toEqual(["alpha", "beta"]);
    await user.click(screen.getByRole("button", { name: "rules.col.name" }));
    expect(names()).toEqual(["beta", "alpha"]);
  });

  test("shows fifty to a page", async () => {
    const user = userEvent.setup();
    open(
      Array.from({ length: 51 }, (_, at) =>
        rule(`r${String(at).padStart(2, "0")}`),
      ),
    );

    expect(await screen.findByText("rules.range 1 50 51")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "rules.next" }));
    expect(screen.getByText("rules.range 51 51 51")).toBeTruthy();
    expect(screen.getByRole("button", { name: "r50" })).toBeTruthy();
  });
});

describe("when a rule was changed", () => {
  test("stands newest first, saying who changed it", async () => {
    open([
      rule("older", { changed: { at: "2026-01-05T00:00:00Z" } }),
      rule("newer", {
        changed: { at: "2026-03-05T00:00:00Z", by: "Sam" },
      }),
    ]);

    expect(await screen.findByText(/, Sam$/)).toBeTruthy();
    expect(names()).toEqual(["newer", "older"]);
  });

  test("is no column where the app is not told", async () => {
    open([rule("b"), rule("a")]);

    expect(await screen.findByRole("button", { name: "a" })).toBeTruthy();
    expect(screen.queryByText("rules.col.changed")).toBeNull();
    expect(names()).toEqual(["a", "b"]);
  });
});
