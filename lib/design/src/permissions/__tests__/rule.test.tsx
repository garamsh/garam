import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, test, vi } from "vitest";

import { type PermissionsEnv, PermissionsProvider } from "../env";
import type { PermissionsPort, RuleChange, RuleDetail } from "../port";
import { RuleView, type RuleTabsAddress } from "../rule";

afterEach(cleanup);

const env: PermissionsEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  label: (_, id) => id,
  why: (error) => (error as Error).message,
};

const detail = (of: Partial<RuleDetail> = {}): RuleDetail => ({
  rule: {
    id: "r1",
    name: "refunds",
    effect: "allow",
    draft: false,
    removable: true,
  },
  current: 2,
  versions: [
    { version: 1, author: "Jo", body: { kind: "text", text: "old" } },
    {
      version: 2,
      author: "Sam",
      body: {
        kind: "text",
        text: "new",
        choices: {
          who: [],
          actions: ["iam:document.read"],
          where: [],
          when: [],
        },
      },
    },
  ],
  names: {
    org: { grn: "org", name: "Acme" },
    members: [],
    teams: [],
    bots: [],
    projects: [],
    installations: [],
    operators: [],
    clusters: [],
    actions: ["iam:document.read", "iam:document.write"],
    catalogue: [],
  },
  mayWrite: true,
  ...of,
});

function open(
  of?: Partial<RuleDetail>,
  stop?: PermissionsPort["stop"],
  history?: PermissionsPort["history"],
  tabs?: RuleTabsAddress,
) {
  const port: PermissionsPort = {
    rules: vi.fn(),
    names: vi.fn(),
    ask: vi.fn(),
    rule: async () => detail(of),
    activate: vi.fn(async () => {}),
    use: vi.fn(async () => {}),
    remove: vi.fn(async () => {}),
    stop,
    history,
  };
  const back = vi.fn();
  render(
    <PermissionsProvider env={env}>
      <RuleView
        port={port}
        org={`org-${Math.random()}`}
        rule="r1"
        back={back}
        edit={() => {}}
        test={() => {}}
        tabs={tabs}
      />
    </PermissionsProvider>,
  );
  return { port, back };
}

describe("one permission rule", () => {
  test("says which of a kind's permissions it names", async () => {
    const user = userEvent.setup();
    open();

    await user.click(
      await screen.findByRole("button", { name: "rules.group.document" }),
    );

    const row = screen.getByRole("cell", { name: "iam:document.write" });
    expect(row.parentElement?.textContent).toContain("rules.view.missing");
  });

  test("says who and where of a rule its text cannot be read into", async () => {
    open({
      rule: {
        ...detail().rule,
        says: {
          kind: "role",
          role: "read",
          subject: "Jo",
          over: "the plan page",
        },
      },
      versions: [
        { version: 2, author: "Sam", body: { kind: "text", text: "new" } },
      ],
    });

    expect(await screen.findByText("Jo")).toBeTruthy();
    const facts = screen.getByText("the plan page").closest("dl");
    expect(facts?.textContent).not.toContain("rules.view.codeRule");
  });

  test("puts an earlier version in use once confirmed", async () => {
    const user = userEvent.setup();
    const { port } = open();

    await user.click(
      await screen.findByRole("button", { name: /rules.view.tab.versions/ }),
    );
    await user.click(screen.getByRole("radio", { name: "v1" }));
    await user.click(
      screen.getByRole("button", { name: "rules.view.useVersion" }),
    );
    expect(port.use).not.toHaveBeenCalled();
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "rules.view.confirm",
      }),
    );

    expect(port.use).toHaveBeenCalledWith(expect.any(String), "r1", 1);
  });

  test("goes back once the rule is deleted", async () => {
    const user = userEvent.setup();
    const { port, back } = open();

    await user.click(
      await screen.findByRole("button", { name: "rules.view.more" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "rules.delete" }));
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "rules.delete",
      }),
    );

    expect(port.remove).toHaveBeenCalledWith(expect.any(String), "r1");
    expect(back).toHaveBeenCalled();
  });

  test("offers no change to one who may not write", async () => {
    open({ mayWrite: false });

    await screen.findByRole("heading", { name: "refunds" });
    expect(
      screen.queryByRole("button", { name: "rules.view.edit" }),
    ).toBeNull();
  });
});

describe("stopping a rule", () => {
  async function choose(of?: Partial<RuleDetail>, stops = true) {
    const user = userEvent.setup();
    const stop = vi.fn(async () => {});
    open(of, stops ? stop : undefined);
    const more = await screen.findByRole("button", {
      name: "rules.view.more",
    });
    await user.click(more);
    return { user, stop };
  }
  const item = () =>
    screen.queryByRole("menuitem", { name: "rules.view.stop" });

  test("asks first, then stops the rule", async () => {
    const { user, stop } = await choose();
    await user.click(item()!);
    expect(stop).not.toHaveBeenCalled();
    // The button says what it does, not that something is applied.
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "rules.view.stop",
      }),
    );
    expect(stop).toHaveBeenCalledTimes(1);
  });

  const made = detail().rule;

  test.each([
    ["a draft", { rule: { ...made, draft: true } }, true],
    [
      "a rule something else wrote",
      { rule: { ...made, origin: "bots" } },
      true,
    ],
    ["a caller who may not write it", { mayWrite: false }, true],
    ["an app that cannot", {}, false],
  ])("is not offered for %s", async (_, of, stops) => {
    await choose(of, stops);
    expect(screen.getByRole("menu")).toBeInTheDocument();
    expect(item()).toBeNull();
  });
});

describe("the history of a rule", () => {
  const change = (
    id: string,
    did: RuleChange["did"],
    by = "Sam",
  ): RuleChange => ({ id, at: "2026-01-02T03:04:00Z", by, did });
  const tab = () =>
    screen.queryByRole("button", { name: "rules.view.tab.history" });

  test("says what was done, and compares a version with the one before", async () => {
    const user = userEvent.setup();
    open(undefined, undefined, async () => ({
      items: [
        change("2", { kind: "versionAdded", version: 2 }),
        change("1", { kind: "created" }, "Jo"),
      ],
    }));

    await user.click(
      await screen.findByRole("button", { name: "rules.view.tab.history" }),
    );
    expect(
      screen.getByRole("cell", { name: /rules.view.history.versionAdded 2/ }),
    ).toHaveTextContent("rules.view.note.text");
    expect(
      screen.getByRole("cell", { name: /rules.view.history.created/ }),
    ).toHaveTextContent("Jo");
    await user.click(
      screen.getByRole("button", { name: "rules.view.compare v2" }),
    );

    const changes = screen.getByLabelText("rules.view.changes");
    expect(changes).toHaveTextContent("- old");
    expect(changes).toHaveTextContent("+ new");
  });

  test("reads the older records after the first ones", async () => {
    const user = userEvent.setup();
    const history = vi.fn(async (_org: string, _rule: string, page?: string) =>
      page
        ? { items: [change("1", { kind: "removed" })] }
        : { items: [change("2", { kind: "stopped" })], next: "older" },
    );
    open(undefined, undefined, history);

    await user.click(
      await screen.findByRole("button", { name: "rules.view.tab.history" }),
    );
    await user.click(
      screen.getByRole("button", { name: "rules.view.history.older" }),
    );

    expect(history).toHaveBeenLastCalledWith(expect.any(String), "r1", "older");
    expect(screen.getAllByRole("row")).toHaveLength(3);
    expect(
      screen.queryByRole("button", { name: "rules.view.history.older" }),
    ).toBeNull();
  });

  test("is not offered to one who may not read the audit", async () => {
    const history = vi.fn(async () => null);
    open(undefined, undefined, history);

    await screen.findByRole("heading", { name: "refunds" });
    await vi.waitFor(() => expect(history).toHaveBeenCalled());
    expect(tab()).toBeNull();
  });

  test("is not offered by an app that cannot read it", async () => {
    open();

    await screen.findByRole("heading", { name: "refunds" });
    expect(tab()).toBeNull();
  });
});

describe("a version of a rule", () => {
  test("says when it was written and what it changed", async () => {
    const user = userEvent.setup();
    const [first, second] = detail().versions;
    const named = (version: typeof second, actions: string[]) => ({
      ...version,
      body: {
        kind: "text" as const,
        text: actions.join(),
        choices: { who: [], where: [], when: [], actions },
      },
    });
    open({
      versions: [
        named({ ...first, at: "2020-03-04T09:05:00Z" }, ["iam:document.read"]),
        named({ ...second, at: "2020-03-05T09:05:00Z" }, [
          "iam:document.read",
          "iam:document.write",
        ]),
      ],
    });

    await user.click(
      await screen.findByRole("button", { name: /rules.view.tab.versions/ }),
    );

    const [, newest, oldest] = screen.getAllByRole("row");
    expect(newest).toHaveTextContent(
      "rules.view.note.added iam:document.write",
    );
    expect(newest).toHaveTextContent("2020");
    expect(oldest).toHaveTextContent("rules.view.note.first");
  });
});

describe("a rule whose tab is in the address", () => {
  const address = (shown: RuleTabsAddress["shown"]): RuleTabsAddress => ({
    shown,
    href: (tab) => `/rule?tab=${tab}`,
    show: vi.fn(),
  });
  const named = (name: RegExp) => screen.findByRole("link", { name });

  test("opens on the tab the address says, and hands a press to it", async () => {
    const user = userEvent.setup();
    const tabs = address("versions");
    open(undefined, undefined, undefined, tabs);

    const versions = await named(/rules.view.tab.versions/);
    expect(versions).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("radio", { name: "v1" })).toBeInTheDocument();
    const permissions = await named(/rules.view.tab.permissions/);
    expect(permissions).toHaveAttribute("href", "/rule?tab=permissions");
    await user.click(permissions);
    expect(tabs.show).toHaveBeenCalledWith("permissions");
  });

  test("shows the first tab where the caller has no history", async () => {
    open(undefined, undefined, undefined, address("history"));

    expect(await named(/rules.view.tab.permissions/)).toHaveAttribute(
      "aria-current",
      "page",
    );
  });
});
