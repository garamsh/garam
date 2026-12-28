import { forgetHeld, HeldFor } from "@garam/design/hooks/use-held";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { LanguageProvider } from "../i18n";
import { Permissions } from "./Permissions";
import { Settings } from "../settings/Settings";
import { stubAdministration } from "../testing/stubAdministration";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);
afterEach(forgetHeld);

const rule = {
  id: "r1",
  name: "Members may read",
  kind: "permit",
  version: 1,
  status: "active",
  managedBy: "",
};

type Core = Parameters<typeof Permissions>[0]["core"];

// A space with no document.
const coworkSpace = () =>
  ({
    pages: { list: async () => ({ pages: [], folders: true }) },
    children: async () => [],
  }) as unknown as ReturnType<Core["coworkSpace"]>;

const answering: Core = {
  ...stubAdministration,
  coworkSpace,
  policies: async () => [rule] as never,
  checkPermissions: async () => [],
};
const never = () => new Promise<never>(() => {});
const silent: Core = {
  ...stubAdministration,
  coworkSpace,
  policies: never,
  checkPermissions: never,
};

const drawn = (core: Core, account = "ann") => (
  <HeldFor account={account}>
    <Permissions core={core} org="acme" />
  </HeldFor>
);

// Shows the screen until it has read, then leaves it.
async function readOnce() {
  const shown = render(drawn(answering));
  await screen.findByText(rule.name);
  shown.unmount();
}

describe("the permissions screen come back to", () => {
  test("shows what was read before the core answers again", async () => {
    await readOnce();

    render(drawn(silent));

    expect(screen.getByText(rule.name)).toBeTruthy();
  });

  test("shows another account nothing of it", async () => {
    await readOnce();

    render(drawn(silent, "ben"));

    expect(screen.queryByText(rule.name)).toBeNull();
  });

  test("shows nothing of it after a signing out", async () => {
    await readOnce();

    forgetHeld();
    render(drawn(silent));

    expect(screen.queryByText(rule.name)).toBeNull();
  });

  test("drops it where the read is refused", async () => {
    await readOnce();
    const refused: Core = {
      ...stubAdministration,
      coworkSpace,
      policies: () => Promise.reject(new Error("forbidden")),
      checkPermissions: never,
    };

    const shown = render(drawn(refused));
    await act(async () => {});
    expect(screen.queryByText(rule.name)).toBeNull();
    shown.unmount();
    render(drawn(silent));

    expect(screen.queryByText(rule.name)).toBeNull();
  });

  test("shows nothing of it under another organization", async () => {
    let asked = 0;
    const core = stubCore({
      policies: () => (asked++ ? never() : (Promise.resolve([rule]) as never)),
      checkPermissions: async () => [],
    });
    const settings = (id: string) => (
      <HeldFor account="ann">
        <Settings
          core={core}
          section="permissions"
          show={() => {}}
          changed={() => {}}
          org={{ id, name: id, joinedAt: "", registered: [] }}
          role={{ role: "admin" }}
          finding={false}
          retry={() => {}}
          setFinding={() => {}}
          openPage={() => {}}
          account={{
            signedIn: true,
            signIn: () => {},
            signOut: () => {},
            rename: async () => {},
            openAccount: async () => {},
          }}
        />
      </HeldFor>
    );
    const shown = render(settings("acme"));
    await screen.findByText(rule.name);

    shown.rerender(settings("other"));
    await act(async () => {});

    expect(screen.queryByText(rule.name)).toBeNull();
  });
});

test("writes dates in the app's language, not the computer's", async () => {
  const changed = { ...rule, updatedAt: "2024-01-02T12:00:00Z" };
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {drawn({ ...answering, policies: async () => [changed] as never })}
    </LanguageProvider>,
  );

  expect(await screen.findByText(/1월 2일/)).toBeTruthy();
});

test("the menu's press on Permissions leads back to the list", async () => {
  const core = stubCore({
    ...answering,
    policy: async () => never(),
  } as never);
  render(
    <Settings
      core={core}
      section="permissions"
      show={() => {}}
      changed={() => {}}
      org={{ id: "acme", name: "Acme", joinedAt: "", registered: [] }}
      role={{ role: "admin" }}
      finding={false}
      retry={() => {}}
      setFinding={() => {}}
      openPage={() => {}}
      account={{
        signedIn: true,
        signIn: () => {},
        signOut: () => {},
        rename: async () => {},
        openAccount: async () => {},
      }}
    />,
  );
  fireEvent.click(await screen.findByText(rule.name));
  expect(screen.queryByText(rule.name)).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Permissions" }));

  expect(await screen.findByText(rule.name)).toBeTruthy();
});

describe("a rule of the permissions screen", () => {
  test("saves an edit as a new version of its own effect", async () => {
    const saveRuleVersion = vi.fn(async () => {});
    render(drawn({ ...answering, saveRuleVersion }));
    fireEvent.click(await screen.findByText(rule.name));
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));

    fireEvent.click(await screen.findByRole("button", { name: "Save as v2" }));

    await vi.waitFor(() =>
      expect(saveRuleVersion).toHaveBeenCalledWith(
        "acme",
        "r1",
        "permit",
        "permit;",
      ),
    );
  });

  test("offers no edit where the person is denied the write", async () => {
    render(
      drawn({
        ...answering,
        checkPermissions: async (_org, checks) =>
          checks.map((check) => ({ ...check, decision: "deny" })),
      }),
    );
    fireEvent.click(await screen.findByText(rule.name));

    await screen.findByRole("heading", { name: "r1" });

    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Create rule" })).toBeNull();
  });

  test("says an action it has no word for by its name", async () => {
    const names = await stubAdministration.ruleNames("acme");
    render(
      drawn({
        ...answering,
        checkRule: async () => ({
          status: "ok",
          problems: [],
          choices: { who: [], actions: [], where: [], when: [] },
          text: "permit;",
        }),
        ruleNames: async () => ({
          ...names,
          catalogue: [{ name: "future.thing", principals: [], resources: [] }],
        }),
      }),
    );
    fireEvent.click(await screen.findByText(rule.name));

    expect((await screen.findAllByText("future.thing")).length).toBeGreaterThan(
      0,
    );
  });

  test("edits the text just read, not the one held from before", async () => {
    const saveRuleVersion = vi.fn(async () => {});
    let text = "before;";
    render(
      drawn({
        ...answering,
        saveRuleVersion,
        rule: async (org, id) => {
          const read = await stubAdministration.rule(org, id);
          const [first] = read.versions!;
          return {
            ...read,
            versions: [{ ...first, body: { ...first.body, text } }],
          };
        },
      }),
    );
    fireEvent.click(await screen.findByText(rule.name));
    const edit = await screen.findByRole("button", { name: "Edit" });

    // Someone else saves, after the rule's page read it.
    text = "since;";
    fireEvent.click(edit);
    fireEvent.click(await screen.findByRole("button", { name: "Save as v2" }));

    await vi.waitFor(() =>
      expect(saveRuleVersion).toHaveBeenCalledWith(
        "acme",
        "r1",
        "permit",
        "since;",
      ),
    );
  });

  test("says which lists could not be read, so none is taken as empty", async () => {
    const names = await stubAdministration.ruleNames("acme");
    render(
      drawn({
        ...answering,
        ruleNames: async () => ({ ...names, unread: ["teams", "clusters"] }),
      }),
    );
    fireEvent.click(await screen.findByText(rule.name));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "Could not load: Teams, Clusters",
    );
  });
});
