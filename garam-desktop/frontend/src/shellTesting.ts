import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect } from "vitest";

// The column's menu.
export const spaceMenu = () => screen.getByRole("navigation", { name: "Menu" });

// Opens a menu from its row in the column; a row
// already shown is left as it is, since a click on it folds its list.
export function toMenu(name: string) {
  const row = within(spaceMenu())
    .getAllByRole("button", { name })
    .find((one) => one.hasAttribute("data-row"));
  if (!row) throw new Error(`no row ${name} in the menu`);
  if (row.getAttribute("aria-current") !== "page") fireEvent.click(row);
}

// Shows the list of an organization's teams, people or bots on the
// Teams screen.
export async function toTeamsList(kind: "Teams" | "People" | "Bots") {
  // An organization with no team has no view to choose.
  await screen.findByRole("heading", { name: /^Teams/ });
  await waitFor(() =>
    expect(
      screen.queryByRole("group", { name: "Kind" }) ??
        screen.queryByRole("tab", { name: "List" }),
    ).not.toBeNull(),
  );
  const list = screen.queryByRole("tab", { name: "List" });
  if (list && !screen.queryByRole("group", { name: "Kind" }))
    fireEvent.mouseDown(list, { button: 0 });
  fireEvent.click(
    within(await screen.findByRole("group", { name: "Kind" })).getByRole(
      "button",
      { name: kind },
    ),
  );
}

// Chooses an organization from the column's top.
export function toOrg(name: string) {
  fireEvent.keyDown(
    screen.getByRole("button", { name: "Switch organization" }),
    { key: "Enter" },
  );
  fireEvent.click(screen.getByRole("menuitem", { name }));
}
