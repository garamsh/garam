import { fireEvent, screen, within } from "@testing-library/react";

// The column's menu of the space shown.
export const spaceMenu = () =>
  screen.getByRole("navigation", { name: / menu$/ });

// Opens a menu of the space shown from its row in the column; a row
// already shown is left as it is, since a click on it folds its list.
export function toMenu(name: string) {
  const row = within(spaceMenu())
    .getAllByRole("button", { name })
    .find((one) => one.hasAttribute("data-row"));
  if (!row) throw new Error(`no row ${name} in the menu`);
  if (row.getAttribute("aria-current") !== "page") fireEvent.click(row);
}

// Switches to a space from the column's top.
export function toSpace(name: string) {
  fireEvent.keyDown(screen.getByRole("button", { name: "Switch space" }), {
    key: "Enter",
  });
  fireEvent.click(screen.getByRole("menuitem", { name }));
}
