import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ListIcon } from "lucide-react";
import type { ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { type MenuEnv, MenuProvider } from "../env";
import { MENU_WIDTH, MENU_WIDTH_COOKIE, MenuColumn } from "../column";
import { MenuEntry, MenuGroup } from "../entry";
import {
  type MenuInside,
  type MenuOrg,
  type MenuRow,
  SettingsRow,
  SpaceMenu,
} from "../space-menu";

const env: MenuEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  link: ({ href, ...props }) => <a {...props} href={href} />,
};

const acme = { id: "acme", name: "Acme" };

function show({
  mine = [{ key: "chat", href: "/chat" }],
  organization = [],
  org = acme,
  orgs = [acme],
  inside,
  settings,
}: {
  mine?: MenuRow[];
  organization?: MenuRow[];
  org?: typeof acme | null;
  orgs?: MenuOrg[];
  inside?: MenuInside;
  settings?: ReactNode;
} = {}) {
  return render(
    <MenuProvider env={env}>
      <SpaceMenu
        org={org ?? undefined}
        orgs={orgs}
        join={{}}
        search={() => {}}
        mine={mine}
        organization={organization}
        account={null}
        settings={settings}
        inside={inside}
      />
    </MenuProvider>,
  );
}

describe("SpaceMenu", () => {
  it("draws a link where a row has an address, and a button where not", () => {
    show({ mine: [{ key: "chat", href: "/chat" }, { key: "inbox" }] });

    expect(screen.getByRole("link", { name: "menu.chat" })).toHaveAttribute(
      "href",
      "/chat",
    );
    expect(
      screen.getByRole("button", { name: "menu.inbox" }),
    ).toBeInTheDocument();
  });

  it("names no group for an organization the app has no rows of", () => {
    show();

    expect(
      screen.queryByRole("list", { name: "shell.organization" }),
    ).toBeNull();
  });

  it("draws no key on the search", () => {
    const { container } = show();

    expect(container.querySelector("kbd")).toBeNull();
  });

  it("opens the row's ⋯ menu by a right click", async () => {
    show({
      mine: [
        {
          key: "documents",
          action: {
            buttons: 1,
            content: (
              <DropdownMenu>
                <DropdownMenuTrigger data-more>more</DropdownMenuTrigger>
                <DropdownMenuContent>
                  <DropdownMenuItem>rename</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            ),
          },
        },
      ],
    });

    fireEvent.contextMenu(
      screen.getByRole("button", { name: "menu.documents" }),
    );

    expect(
      await screen.findByRole("menuitem", { name: "rename" }),
    ).toBeInTheDocument();
  });

  it("walks the rows with the arrows and folds the list shown", async () => {
    const fold = vi.fn();
    show({
      mine: [
        {
          key: "bots",
          current: true,
          nests: true,
          list: { out: true, content: <p>bots</p>, fold },
        },
        { key: "documents" },
      ],
    });
    const user = userEvent.setup();

    screen.getByRole("button", { name: "menu.mybots" }).focus();
    await user.keyboard("{ArrowDown}");
    expect(
      screen.getByRole("button", { name: "menu.documents" }),
    ).toHaveFocus();
    await user.keyboard("{ArrowUp}{ArrowLeft}");

    expect(fold).toHaveBeenCalledWith(false);
  });

  it("offers only the way to join where there is no organization", () => {
    show({ org: null, orgs: [] });

    expect(
      screen.getByRole("button", { name: "shell.joinOrg" }),
    ).toHaveTextContent("shell.joinOrg");
    expect(
      screen.queryByRole("button", { name: /shell\.switchOrg/ }),
    ).toBeNull();
  });

  it.each([1, 8])(
    "lists %i organizations and marks the one chosen",
    async (count) => {
      const orgs = [
        acme,
        ...Array.from({ length: count - 1 }, (_, at) => ({
          id: `org-${at}`,
          name: `Org ${at}`,
        })),
      ];
      show({ orgs });
      const user = userEvent.setup();

      await user.click(
        screen.getByRole("button", { name: "shell.switchOrg Acme" }),
      );
      const items = screen.getAllByRole("menuitem");

      // The organizations, and the one that makes another.
      expect(items).toHaveLength(count + 1);
      expect(items.filter((item) => item.ariaCurrent === "true")).toEqual([
        items[0],
      ]);
      expect(items[0].querySelector(".lucide-check")).not.toBeNull();
    },
  );

  it("chooses the organization picked from the list", async () => {
    const chosen = vi.fn();
    show({ orgs: [acme, { id: "miru", name: "Miru", onSelect: chosen }] });
    const user = userEvent.setup();

    await user.click(
      screen.getByRole("button", { name: "shell.switchOrg Acme" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Miru" }));

    expect(chosen).toHaveBeenCalledOnce();
  });

  it.each([{ metaKey: true }, { ctrlKey: true }, { shiftKey: true }])(
    "stays put where a link is clicked to open elsewhere (%o)",
    (modifier) => {
      const chosen = vi.fn();
      show({ mine: [{ key: "chat", href: "/chat", onSelect: chosen }] });
      const link = screen.getByRole("link", { name: "menu.chat" });

      fireEvent.click(link, modifier);
      expect(chosen).not.toHaveBeenCalled();
      fireEvent.click(link);
      expect(chosen).toHaveBeenCalledOnce();
    },
  );
});

describe("SpaceMenu rows", () => {
  const chat: MenuRow = {
    key: "chat",
    href: "/chat",
    current: true,
    here: true,
    nests: true,
    list: { out: true, content: null, fold: () => {} },
    action: { buttons: 1, content: <button type="button">new</button> },
  };

  it("keeps what a chat row offers in sight", () => {
    show({ mine: [chat] });

    expect(
      screen.getByRole("button", { name: "new" }).parentElement,
    ).not.toHaveClass("opacity-0");
  });

  it("marks the row of the screen shown, until its list marks a chat", () => {
    show({ mine: [chat] });

    expect(screen.getByRole("link", { name: "menu.chat" })).toHaveClass(
      "bg-sidebar-accent/60",
      "group-has-[[data-list]_[aria-current]]/row:not-hover:not-has-data-[pending=true]:bg-transparent",
    );
  });

  it("names a row's count and unread mark in the link's own name", () => {
    show({
      mine: [
        { key: "chat", href: "/chat", unread: "2 unread" },
        {
          key: "inbox",
          href: "/inbox",
          count: { text: "3", label: "3 yours" },
        },
      ],
    });

    expect(
      screen.getByRole("link", { name: /menu\.chat/ }),
    ).toHaveAccessibleName(/^menu\.chat ?2 unread$/);
    expect(
      screen.getByRole("link", { name: /menu\.inbox/ }),
    ).toHaveAccessibleName(/^menu\.inbox ?3 yours$/);
    // A span with no role may not be named: the words are text.
    expect(document.querySelector("span[aria-label]")).toBeNull();
  });

  it("marks a row while its screen is on the way", () => {
    show({ mine: [chat] });

    expect(screen.getByRole("link", { name: "menu.chat" })).toHaveClass(
      "has-data-[pending=true]:bg-sidebar-accent",
    );
  });

  it("lays the arrow over a folded row's end, where its mark gives way", () => {
    show({
      mine: [
        {
          key: "documents",
          href: "/documents",
          nests: true,
          unread: "2 unread",
        },
        { key: "inbox", href: "/inbox", count: { text: "3", label: "3" } },
      ],
    });
    const part = (name: RegExp, selector: string) =>
      screen.getByRole("link", { name }).querySelector(selector);

    expect(part(/menu\.documents/, "svg.lucide-chevron-right")).toHaveClass(
      "absolute",
      "touch:opacity-100",
    );
    expect(part(/menu\.documents/, "[data-slot=unread-dot]")).toHaveClass(
      "group-hover/row:opacity-0",
      "touch:opacity-100!",
    );
    // Neither row keeps room beside its end, but where nothing hovers.
    for (const name of [/menu\.documents/, /menu\.inbox/])
      expect(part(name, "[data-room]")).toHaveClass("hidden", "touch:block");
    expect(part(/menu\.inbox/, ".tabular-nums")).not.toHaveClass(
      "group-hover/row:opacity-0",
    );
  });

  it("keeps no arrow on the chats, whose button is always there", () => {
    show({
      mine: [
        {
          key: "chat",
          href: "/chat",
          nests: true,
          list: { out: false, content: null },
          action: { content: <button type="button">new</button>, buttons: 1 },
        },
      ],
    });
    const row = screen.getByRole("link", { name: "menu.chat" });
    const button = screen.getByRole("button", { name: "new" });

    expect(row.querySelector("svg.lucide-chevron-right")).toBeNull();
    expect(button.parentElement).toHaveClass("right-1");
    expect(button.parentElement).not.toHaveClass("opacity-0");
  });
});

describe("the menu of a screen entered", () => {
  it("takes the place of the groups and leads back", () => {
    const find = vi.fn();
    show({
      inside: {
        title: "Cowork",
        back: { href: "/chat/kim" },
        find: { label: "find here", run: find },
        content: <p>pages</p>,
      },
    });

    expect(screen.getByRole("link", { name: "shell.back" })).toHaveAttribute(
      "href",
      "/chat/kim",
    );
    expect(screen.getByText("pages")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "menu.chat" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "find here" }));
    expect(find).toHaveBeenCalled();
  });

  it("has no search where the screen gives none", () => {
    show({
      inside: { title: "Settings", back: {}, content: null },
    });

    expect(screen.queryByRole("button", { name: "shell.search" })).toBeNull();
  });
});

describe("the organization's name", () => {
  it("offers the organizations and a new one, and nothing else", async () => {
    const user = userEvent.setup();
    show({ orgs: [acme, { id: "other", name: "Other" }] });

    await user.click(
      screen.getByRole("button", { name: "shell.switchOrg Acme" }),
    );

    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["AAcme", "OOther", "shell.newOrg"]);
  });
});

describe("SettingsRow", () => {
  it("says what the settings ask for", () => {
    show({ settings: <SettingsRow label="Settings" attention="sign in" /> });

    expect(
      screen.getByRole("button", { name: /Settings/ }),
    ).toHaveAccessibleName(/sign in/);
  });
});

describe("MenuColumn", () => {
  function column() {
    const view = render(
      <MenuProvider env={env}>
        <MenuColumn>menu</MenuColumn>
      </MenuProvider>,
    );
    return { view, edge: screen.getByRole("separator") };
  }
  const width = (edge: HTMLElement) =>
    Number(edge.getAttribute("aria-valuenow"));

  it("is moved by the arrows, kept, and put back by two presses", () => {
    window.localStorage.clear();
    const first = column();
    expect(width(first.edge)).toBe(MENU_WIDTH.start);

    fireEvent.keyDown(first.edge, { key: "ArrowRight" });
    expect(width(first.edge)).toBe(MENU_WIDTH.start + MENU_WIDTH.step);
    first.view.unmount();

    const again = column();
    expect(width(again.edge)).toBe(MENU_WIDTH.start + MENU_WIDTH.step);
    fireEvent.doubleClick(again.edge);
    expect(width(again.edge)).toBe(MENU_WIDTH.start);
  });

  it("stops at its narrowest and widest", () => {
    window.localStorage.clear();
    const { edge } = column();

    fireEvent.keyDown(edge, { key: "Home" });
    fireEvent.keyDown(edge, { key: "ArrowLeft" });
    expect(width(edge)).toBe(MENU_WIDTH.least);
    fireEvent.keyDown(edge, { key: "End" });
    fireEvent.keyDown(edge, { key: "ArrowRight" });
    expect(width(edge)).toBe(MENU_WIDTH.most);
    fireEvent.keyDown(edge, { key: "Enter" });
  });

  it("follows a drag", () => {
    window.localStorage.clear();
    const { edge } = column();

    fireEvent.pointerDown(edge, { button: 0, clientX: 300 });
    fireEvent(edge, new MouseEvent("pointermove", { clientX: 340 }));
    fireEvent(edge, new MouseEvent("pointerup", { clientX: 340 }));

    expect(width(edge)).toBe(MENU_WIDTH.start + 40);
    fireEvent.keyDown(edge, { key: "Enter" });
  });

  const dragTo = (edge: HTMLElement, x: number) => {
    fireEvent.pointerDown(edge, { button: 0, clientX: 300 });
    fireEvent(edge, new MouseEvent("pointermove", { clientX: x }));
    fireEvent(edge, new MouseEvent("pointerup", { clientX: x }));
  };

  it("opens at the start where what was kept is no width", () => {
    for (const kept of ["wide", "-5", "10000", "300.5", ""]) {
      window.localStorage.setItem("garam.menu.width", kept);
      const { view, edge } = column();
      expect(width(edge)).toBe(MENU_WIDTH.start);
      view.unmount();
    }
  });

  it("widens where the device lets nothing be kept", () => {
    window.localStorage.clear();
    const refused = vi
      .spyOn(Storage.prototype, "setItem")
      .mockImplementation(() => {
        throw new Error("refused");
      });
    const { edge } = column();

    dragTo(edge, 340);
    expect(width(edge)).toBe(MENU_WIDTH.start + 40);
    refused.mockRestore();
    fireEvent.keyDown(edge, { key: "Enter" });
  });

  it("stops a drag at its narrowest and widest", () => {
    window.localStorage.clear();
    const { edge } = column();

    dragTo(edge, -900);
    expect(width(edge)).toBe(MENU_WIDTH.least);
    dragTo(edge, 2000);
    expect(width(edge)).toBe(MENU_WIDTH.most);
    fireEvent.keyDown(edge, { key: "Enter" });
  });

  it("takes half a narrow window at most, and keeps the width chosen", () => {
    window.localStorage.setItem("garam.menu.width", "480");
    const whole = window.innerWidth;
    window.innerWidth = 800;
    const { view, edge } = column();

    expect(width(edge)).toBe(400);
    fireEvent.keyDown(edge, { key: "ArrowRight" });
    expect(window.localStorage.getItem("garam.menu.width")).toBe("480");
    window.innerWidth = whole;
    fireEvent(window, new Event("resize"));
    expect(width(edge)).toBe(480);
    view.unmount();
  });

  it("hears another window after a drag that ended where it began", () => {
    window.localStorage.clear();
    const { edge } = column();

    fireEvent.pointerDown(edge, { button: 0, clientX: 300 });
    fireEvent(edge, new MouseEvent("pointermove", { clientX: 340 }));
    fireEvent(edge, new MouseEvent("pointermove", { clientX: 300 }));
    fireEvent(edge, new MouseEvent("pointerup", { clientX: 300 }));
    window.localStorage.setItem("garam.menu.width", "360");
    fireEvent(window, new StorageEvent("storage"));

    expect(width(edge)).toBe(360);
    fireEvent.keyDown(edge, { key: "Enter" });
  });

  it("is drawn by a server at the width it read, and writes the cookie", () => {
    window.localStorage.clear();
    const markup = renderToString(
      <MenuProvider env={env}>
        <MenuColumn served={360}>menu</MenuColumn>
      </MenuProvider>,
    );
    expect(markup).toContain('aria-valuenow="360"');

    const { edge } = column();
    fireEvent.keyDown(edge, { key: "ArrowRight" });
    expect(document.cookie).toContain(`${MENU_WIDTH_COOKIE}=316`);
    fireEvent.keyDown(edge, { key: "Enter" });
    expect(document.cookie).not.toContain(MENU_WIDTH_COOKIE);
  });
});

describe("the focus and the scroll as a menu is entered and left", () => {
  const menu = (
    inside?: MenuInside,
    settings?: ReactNode,
    current?: "cowork",
    after?: ReactNode,
  ) => (
    <MenuProvider env={env}>
      <SpaceMenu
        org={acme}
        orgs={[acme]}
        join={{}}
        search={() => {}}
        mine={[{ key: "chat", href: "/chat" }]}
        organization={[
          { key: "cowork", onSelect: () => {}, current: current === "cowork" },
        ]}
        settings={settings}
        after={after}
        account={null}
        inside={inside}
      />
    </MenuProvider>
  );
  const entered: MenuInside = {
    title: "Cowork",
    back: {},
    content: (
      <MenuGroup label="Mine">
        <MenuEntry icon={ListIcon} label="Recent" current />
        <MenuEntry icon={ListIcon} label="Files" />
      </MenuGroup>
    ),
  };

  it("puts the focus on the way back, then on the row it was entered by", () => {
    const view = render(menu());
    const row = () => screen.getByRole("button", { name: "menu.cowork" });
    fireEvent.click(row());

    view.rerender(menu(entered));
    const back = screen.getByRole("button", { name: "shell.back" });
    expect(back).toHaveFocus();
    fireEvent.click(back);
    view.rerender(menu());

    expect(row()).toHaveFocus();
  });

  it("leaves the focus where Cowork was entered some other way", () => {
    const view = render(menu());
    // A row was pressed earlier, then something outside the menu.
    fireEvent.click(screen.getByRole("button", { name: "menu.cowork" }));
    fireEvent.pointerDown(document.body);
    (document.activeElement as HTMLElement | null)?.blur();

    view.rerender(menu(entered));

    expect(
      screen.getByRole("button", { name: "shell.back" }),
    ).not.toHaveFocus();
  });

  it("returns to the settings' row where the settings were entered by it", () => {
    const view = render(menu(undefined, <SettingsRow label="Settings" />));
    fireEvent.click(screen.getByRole("link", { name: "menu.chat" }));
    const settings = () => screen.getByRole("button", { name: "Settings" });
    fireEvent.click(settings());

    view.rerender(menu(entered));
    expect(screen.getByRole("button", { name: "shell.back" })).toHaveFocus();
    view.rerender(menu(undefined, <SettingsRow label="Settings" />));

    expect(settings()).toHaveFocus();
  });

  it("returns to the row of the screen come back to, entered another way", () => {
    const view = render(menu(entered));

    view.rerender(menu(undefined, undefined, "cowork"));

    expect(screen.getByRole("button", { name: "menu.cowork" })).toHaveFocus();
  });

  it("waits for a list that arrives late to scroll back to it", async () => {
    // jsdom lays nothing out: a list scrolls as far as its rows.
    const at = new WeakMap<Element, number>();
    const held = vi
      .spyOn(Element.prototype, "scrollTop", "get")
      .mockImplementation(function (this: Element) {
        return at.get(this) ?? 0;
      });
    const set = vi
      .spyOn(Element.prototype, "scrollTop", "set")
      .mockImplementation(function (this: Element, to: number) {
        at.set(this, Math.min(to, this.querySelectorAll("li").length * 20));
      });
    const late = (
      <ul>
        {Array.from({ length: 6 }, (_, i) => (
          <li key={i}>chat</li>
        ))}
      </ul>
    );
    const view = render(menu(undefined, undefined, undefined, late));
    const list = () => screen.getByRole("navigation");
    list().scrollTop = 80;
    fireEvent.scroll(list());

    view.rerender(menu(entered));
    view.rerender(menu());
    // The short list holds it higher, and that is not the place left.
    fireEvent.scroll(list());
    view.rerender(menu(undefined, undefined, undefined, late));

    await waitFor(() => expect(list().scrollTop).toBe(80));
    held.mockRestore();
    set.mockRestore();
  });

  it("walks the entries of the entered menu with the arrows", () => {
    render(menu(entered));
    const first = screen.getByRole("button", { name: "Recent" });
    first.focus();

    fireEvent.keyDown(first, { key: "ArrowDown" });

    expect(screen.getByRole("button", { name: "Files" })).toHaveFocus();
  });

  it("brings the groups back scrolled as they were left", () => {
    const view = render(menu());
    const list = () => screen.getByRole("navigation");
    list().scrollTop = 80;
    fireEvent.scroll(list());

    view.rerender(menu(entered));
    expect(list().scrollTop).toBe(0);
    view.rerender(menu());

    expect(list().scrollTop).toBe(80);
  });
});
