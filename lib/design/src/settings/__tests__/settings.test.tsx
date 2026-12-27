import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { handsFull } from "../../hooks/use-handed";
import { MenuProvider } from "../../menu/env";
import { ClusterSection, OrganizationConnectors } from "../clusters";
import { SettingsProvider } from "../env";
import { SettingsRow, useShownRow } from "../frame";
import { GeneralSettings } from "../general";
import { ANY, MembersSettings, PendingInvitations } from "../members";
import { SettingsEntries, SettingsFind } from "../menu";
import { NotificationSettings } from "../notifications";
import { PermissionSettings } from "../permissions";
import { ProfileSettings } from "../profile";

const t = (word: string, values?: Record<string, string>) =>
  [word, ...Object.values(values ?? {})].join(" ");

function show(node: ReactNode) {
  return render(
    <MenuProvider env={{ t, link: (props) => <a {...props} /> }}>
      <SettingsProvider env={{ t }}>{node}</SettingsProvider>
    </MenuProvider>,
  );
}

const roles = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
];

const people = [
  {
    id: "1",
    name: "Kim Minji",
    role: "admin",
    teams: [{ value: "a", label: "Design" }],
    actions: [],
  },
  { id: "2", name: "Lee Jun", role: "member", teams: [], actions: [] },
];

function Members(props: { failure?: string; retry?: () => void }) {
  const [team, setTeam] = useState(ANY);
  const [role, setRole] = useState(ANY);
  return (
    <MembersSettings
      members={props.failure ? undefined : people}
      roles={roles}
      team={team}
      chooseTeam={setTeam}
      role={role}
      chooseRole={setRole}
      {...props}
    />
  );
}

const names = () =>
  Array.from(
    document.querySelectorAll("[data-name]"),
    (one) => one.textContent,
  );

describe("the menu's rows", () => {
  const to = (key: string) => ({ href: `/${key}` });

  it("leaves out a screen not given, and a group with none", () => {
    show(<SettingsEntries screens={["profile", "look"]} to={to} />);
    expect(screen.getByRole("link", { name: "prefs.look" })).toBeDefined();
    expect(screen.queryByRole("link", { name: "prefs.ai" })).toBeNull();
    expect(screen.queryByText("prefs.organization")).toBeNull();
  });

  it("holds what it says while reading in a list item", () => {
    show(<SettingsEntries screens={["profile"]} reading to={to} />);
    const list = screen.getByRole("list", { name: "prefs.organization" });
    expect(Array.from(list.children, (one) => one.tagName)).toEqual(["LI"]);
  });

  it("goes to the row looked for, and lists no row of a screen left out", async () => {
    const pick = vi.fn();
    show(
      <SettingsFind
        open
        onOpenChange={() => {}}
        screens={["look"]}
        rows={[
          { screen: "look", row: "theme", label: "Theme" },
          { screen: "members", row: "invite", label: "Invite" },
        ]}
        pick={pick}
      />,
    );
    expect(screen.queryByText("Invite")).toBeNull();
    await userEvent.click(screen.getByText("Theme"));
    expect(pick).toHaveBeenCalledWith("look", "theme");
  });
});

it("puts the focus on a row drawn after it was looked for", async () => {
  const shown = vi.fn();
  function Screen() {
    const [read, setRead] = useState(false);
    const root = useShownRow("late", shown);
    return (
      <div ref={root}>
        <button onClick={() => setRead(true)}>read</button>
        {read && <SettingsRow id="late" title="Late" />}
      </div>
    );
  }
  // jsdom has no layout, so it has nothing to scroll.
  Element.prototype.scrollIntoView = vi.fn();
  show(<Screen />);
  await userEvent.click(screen.getByText("read"));
  await vi.waitFor(() => expect(shown).toHaveBeenCalled());
  expect(document.activeElement?.getAttribute("data-setting")).toBe("late");
});

describe("the members screen's tabs", () => {
  it("draws them and leaves the counting to them", () => {
    function Screen() {
      return (
        <MembersSettings
          members={people}
          roles={roles}
          team={ANY}
          chooseTeam={() => {}}
          role={ANY}
          chooseRole={() => {}}
          tabs={<nav aria-label="tabs">Projects 3</nav>}
        />
      );
    }
    show(<Screen />);
    expect(screen.getByRole("navigation", { name: "tabs" })).toBeDefined();
    const head = screen.getByRole("heading", { level: 1 }).parentElement;
    expect(head?.textContent).toBe("prefs.members");
  });
});

describe("members", () => {
  it("narrows by name and by role", async () => {
    show(<Members />);
    await userEvent.type(screen.getByRole("searchbox"), "lee");
    expect(names()).toEqual(["Lee Jun"]);
    await userEvent.clear(screen.getByRole("searchbox"));
    await userEvent.click(screen.getByRole("combobox", { name: "prefs.role" }));
    await userEvent.click(screen.getByRole("option", { name: "Admin" }));
    expect(names()).toEqual(["Kim Minji"]);
  });

  it("says the read failed and offers it again", async () => {
    const retry = vi.fn();
    show(<Members failure="no answer" retry={retry} />);
    expect(screen.getByRole("alert").textContent).toBe("no answer");
    expect(screen.queryByText("prefs.nobody")).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "prefs.retry" }));
    expect(retry).toHaveBeenCalled();
  });

  it("draws no invitations where there are none and they were read", () => {
    show(<PendingInvitations invitations={[]} revoke={() => {}} />);
    expect(screen.queryByRole("region")).toBeNull();
  });

  it("says invitations could not be read", () => {
    show(<PendingInvitations failure="no answer" revoke={() => {}} />);
    expect(screen.getByRole("alert").textContent).toBe("no answer");
  });
});

it("says the clusters could not be read, not that there are none", () => {
  show(<OrganizationConnectors empty="none" failure="no answer" />);
  expect(screen.getByRole("alert").textContent).toBe("no answer");
  expect(screen.queryByText("none")).toBeNull();
});

it("puts errands back where the save fails", async () => {
  show(
    <GeneralSettings
      name="Acme"
      address="acme"
      copy={async () => {}}
      errands={{
        on: false,
        choose: () => Promise.reject(new Error("refused")),
      }}
    />,
  );
  await userEvent.click(screen.getByRole("switch"));
  expect((await screen.findByRole("alert")).textContent).toBe("refused");
  expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("false");
});

it("keeps a notification's row where its choice was not read", () => {
  show(
    <NotificationSettings
      kinds={[{ id: "dm", label: "Messages" }]}
      choose={() => {}}
      failure="no answer"
    />,
  );
  const toggle = screen.getByRole("switch", { name: "Messages" });
  expect(toggle.hasAttribute("disabled")).toBe(true);
});

it("disconnects only once the person says yes", async () => {
  const disconnect = vi.fn();
  show(
    <ProfileSettings
      account={{ signedIn: true, signOut: () => {}, disconnect }}
    />,
  );
  await userEvent.click(
    screen.getByRole("button", { name: "prefs.disconnect" }),
  );
  expect(disconnect).not.toHaveBeenCalled();
  const row = document.querySelector<HTMLElement>(
    '[data-setting="disconnect"]',
  )!;
  await userEvent.click(
    within(row).getByRole("button", { name: "prefs.disconnect" }),
  );
  expect(disconnect).toHaveBeenCalled();
});

it("has a name being changed in hand until it is saved or left", async () => {
  show(
    <ProfileSettings
      account={{
        signedIn: true,
        name: "Sam",
        rename: async () => {},
        signOut: () => {},
      }}
    />,
  );
  await userEvent.click(screen.getByRole("button", { name: "prefs.change" }));
  expect(handsFull()).toBe(false);
  await userEvent.type(screen.getByRole("textbox"), "my");
  expect(handsFull()).toBe(true);
  await userEvent.click(screen.getByRole("button", { name: "prefs.save" }));
  expect(handsFull()).toBe(false);
});

describe("a row with a menu", () => {
  it("keeps the menu at its end, outside what wraps", () => {
    show(
      <SettingsRow title="Kim" menu={<button type="button">more</button>}>
        <span>Admin</span>
      </SettingsRow>,
    );
    const menu = screen.getByRole("button", { name: "more" });
    const row = menu.closest("[data-slot=settings-row]") as HTMLElement;
    expect(row.lastElementChild).toBe(menu);
    expect(row.classList.contains("flex-wrap")).toBe(false);
    expect(menu.previousElementSibling?.textContent).toBe("KimAdmin");
  });

  it("holds every member's end in the menu's place", () => {
    show(<Members />);
    for (const row of document.querySelectorAll("[data-slot=settings-row]")) {
      expect(row.classList.contains("flex-wrap")).toBe(false);
    }
  });
});

describe("permission rules", () => {
  const rule = (id: string, managed?: boolean) => ({
    id,
    name: `rule ${id}`,
    value: "active",
    managed,
  });
  const rules = (rows: ReturnType<typeof rule>[]) =>
    show(<PermissionSettings may={[]} rules={rows} reload={() => {}} />);

  it("folds the ones the platform wrote into one row that opens", async () => {
    rules([rule("a"), rule("b", true), rule("c", true)]);
    expect(screen.getByText("rule a")).toBeDefined();
    expect(screen.queryByText("rule b")).toBeNull();
    const fold = screen.getByRole("button", { name: /prefs.managedRules/ });
    expect(fold.textContent).toContain("2");
    expect(fold.getAttribute("aria-expanded")).toBe("false");

    await userEvent.click(fold);

    expect(screen.getByText("rule b")).toBeDefined();
    expect(screen.getByText("rule c")).toBeDefined();
  });

  it("draws no fold where a person wrote every rule", () => {
    rules([rule("a")]);
    expect(
      screen.queryByRole("button", { name: /prefs.managedRules/ }),
    ).toBeNull();
  });
});

describe("the clusters", () => {
  const button = (name: string) => <button type="button">{name}</button>;

  it("puts a row's state by its name and its menu at the end", () => {
    show(
      <ClusterSection
        count={1}
        clusters={[
          {
            id: "1",
            name: "office",
            state: <span>connected</span>,
            menu: button("row more"),
          },
        ]}
      />,
    );
    const menu = screen.getByRole("button", { name: "row more" });
    const row = menu.closest("[data-slot=settings-row]") as HTMLElement;
    expect(row.lastElementChild).toBe(menu);
    expect(row.textContent).toContain("officeconnected");
  });

  it("holds the heading's menu in the column of the rows'", () => {
    show(
      <ClusterSection
        clusters={[]}
        action={button("register")}
        menu={button("more")}
      />,
    );
    const end = screen.getByRole("button", { name: "more" })
      .parentElement as HTMLElement;
    expect(end.className).toContain("mr-[calc(--spacing(4)+1px)]");
    expect(end.textContent).toBe("registermore");
  });

  it("draws nothing where there is none and a notice says so", () => {
    show(<ClusterSection clusters={[]} notice={<p>no place</p>} />);
    expect(screen.getByText("no place")).toBeDefined();
    expect(screen.queryByRole("list")).toBeNull();
    expect(screen.queryByText("prefs.reading")).toBeNull();
  });
});
