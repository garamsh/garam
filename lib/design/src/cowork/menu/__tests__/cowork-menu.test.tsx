import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FileTextIcon } from "lucide-react";
import { describe, expect, it, vi } from "vitest";

import { type MenuEnv, MenuProvider } from "../../../menu/env";
import { CoworkMenu, type CoworkMenuWords } from "../cowork-menu";

const words: CoworkMenuWords = {
  find: "Find in Cowork",
  recent: "Recent",
  files: "Files",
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
        find={() => {}}
        recent={{ href: "/cowork" }}
        favorites={[]}
        {...over}
      >
        <p>tree</p>
      </CoworkMenu>
    </MenuProvider>,
  );

describe("CoworkMenu", () => {
  it("opens the search and marks the screen shown", async () => {
    const find = vi.fn();
    draw({ find, recent: { href: "/cowork", current: true } });

    await userEvent.click(screen.getByRole("button", { name: words.find }));

    expect(find).toHaveBeenCalledOnce();
    expect(screen.getByRole("link", { name: "Recent" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("draws the files only where the app has that screen", () => {
    draw();
    expect(screen.queryByText("Files")).toBeNull();

    draw({ files: { onSelect: () => {} } });
    expect(screen.getByRole("button", { name: "Files" })).toBeVisible();
  });

  it("lists the favorites above the tree, and no empty group", async () => {
    draw();
    expect(screen.queryByRole("region", { name: "Favorites" })).toBeNull();

    const open = vi.fn();
    draw({
      favorites: [{ id: "a", icon: FileTextIcon, title: "", onSelect: open }],
    });
    const group = screen.getByRole("region", { name: "Favorites" });
    await userEvent.click(
      within(group).getByRole("button", { name: "Untitled" }),
    );

    expect(open).toHaveBeenCalledOnce();
    expect(
      screen.getAllByRole("region", { name: "Pages" })[1],
    ).toHaveTextContent("tree");
  });
});
