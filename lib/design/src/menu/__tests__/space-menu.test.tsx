import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { type MenuEnv, MenuProvider } from "../env";
import { type MenuRow, SpaceMenu } from "../space-menu";

const env: MenuEnv = {
  t: (word, values) => [word, ...Object.values(values ?? {})].join(" "),
  link: ({ href, ...props }) => <a {...props} href={href} />,
};

function show({
  mine = [{ key: "chat", href: "/chat" }],
  organization = [],
}: {
  mine?: MenuRow[];
  organization?: MenuRow[];
} = {}) {
  return render(
    <MenuProvider env={env}>
      <SpaceMenu
        org={{ id: "acme", name: "Acme" }}
        orgs={[{ id: "acme", name: "Acme" }]}
        home={{ href: "/acme" }}
        join={{}}
        search={() => {}}
        mine={mine}
        organization={organization}
        account={null}
        settings={null}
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

  it("shows neither a Store nor a shortcut the app does not give", () => {
    const { container } = show();

    expect(screen.queryByRole("button", { name: "menu.store" })).toBeNull();
    expect(container.querySelector("kbd")).toBeNull();
  });

  it("opens the row's ⋯ by a right click", () => {
    const opened = vi.fn();
    show({
      mine: [
        {
          key: "documents",
          action: {
            buttons: 1,
            content: (
              <button data-more onKeyDown={(event) => opened(event.key)}>
                more
              </button>
            ),
          },
        },
      ],
    });

    fireEvent.contextMenu(
      screen.getByRole("button", { name: "menu.documents" }),
    );

    expect(opened).toHaveBeenCalledWith("Enter");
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
});
