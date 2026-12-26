import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FileTextIcon } from "lucide-react";
import { useContext } from "react";
import { describe, expect, it, vi } from "vitest";

import { type MenuEnv, MenuProvider } from "../../../menu/env";
import { LitAbove } from "../../tree/lit-above";
import { CoworkMenu, type CoworkMenuWords } from "../cowork-menu";

const words: CoworkMenuWords = {
  recent: "Recent",
  favorites: "Favorites",
  pages: "Pages",
  untitled: "Untitled",
};

const env: MenuEnv = {
  t: (word) => word,
  link: ({ href, ...props }) => <a {...props} href={href} />,
};

const draw = (over: Partial<Parameters<typeof CoworkMenu>[0]> = {}) =>
  render(
    <MenuProvider env={env}>
      <CoworkMenu
        words={words}
        recent={{ href: "/cowork" }}
        favorites={[]}
        {...over}
      >
        <p>tree</p>
      </CoworkMenu>
    </MenuProvider>,
  );

describe("CoworkMenu", () => {
  it("marks the screen shown", () => {
    draw({ recent: { href: "/cowork", current: true } });

    expect(screen.getByRole("link", { name: "Recent" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("lists the favorites above the tree, and no empty group", async () => {
    draw();
    expect(screen.queryByRole("list", { name: "Favorites" })).toBeNull();

    const open = vi.fn();
    draw({
      favorites: [{ id: "a", icon: FileTextIcon, title: "", onSelect: open }],
    });
    const group = screen.getByRole("list", { name: "Favorites" });
    await userEvent.click(
      within(group).getByRole("button", { name: "Untitled" }),
    );

    expect(open).toHaveBeenCalledOnce();
    expect(
      screen.getAllByRole("region", { name: "Pages" })[1],
    ).toHaveTextContent("tree");
  });

  it("has a row of the files only where the app has that screen", async () => {
    draw();
    expect(screen.queryByRole("button", { name: "Files" })).toBeNull();

    const open = vi.fn();
    draw({ files: { label: "Files", onSelect: open } });
    await userEvent.click(screen.getByRole("button", { name: "Files" }));

    expect(open).toHaveBeenCalledOnce();
  });
});

// Stands for the tree: a row of page "a", which says whether it is lit.
function Rows() {
  const above = useContext(LitAbove);
  return (
    <button type="button" data-tree-row="a">
      {above === "a" ? "dark" : "lit"}
    </button>
  );
}

describe("a page both kept at hand and in the tree", () => {
  const menu = (current: boolean) => (
    <MenuProvider env={env}>
      <CoworkMenu
        words={words}
        recent={{ href: "/cowork" }}
        favorites={[
          {
            id: "a",
            icon: FileTextIcon,
            title: "A",
            current,
            onSelect: () => {},
          },
        ]}
      >
        <Rows />
      </CoworkMenu>
    </MenuProvider>
  );
  const favorite = () => screen.getByRole("button", { name: "A" });
  const row = () => screen.getByRole("button", { name: /lit|dark/ });

  it("lights the tree's row where nothing says it was entered above", () => {
    render(menu(true));

    expect(favorite()).not.toHaveAttribute("aria-current");
    expect(row()).toHaveTextContent("lit");
  });

  it("lights the row it was opened from, and no other", async () => {
    const view = render(menu(false));
    await userEvent.click(favorite());
    view.rerender(menu(true));

    expect(favorite()).toHaveAttribute("aria-current", "page");
    expect(row()).toHaveTextContent("dark");

    await userEvent.click(row());

    expect(favorite()).not.toHaveAttribute("aria-current");
    expect(row()).toHaveTextContent("lit");
  });

  it("forgets the favorite once another page is open", async () => {
    const view = render(menu(false));
    await userEvent.click(favorite());
    view.rerender(menu(true));
    view.rerender(menu(false));
    view.rerender(menu(true));

    expect(favorite()).not.toHaveAttribute("aria-current");
    expect(row()).toHaveTextContent("lit");
  });
});
