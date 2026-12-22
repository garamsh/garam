import { fireEvent, screen, within } from "@testing-library/react";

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
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "List" }), {
    button: 0,
  });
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
