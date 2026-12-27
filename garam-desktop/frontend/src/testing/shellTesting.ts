import { fireEvent, screen, within } from "@testing-library/react";

// The column's menu.
// The Store has no button in the column; Ctrl+K opens it, signed in or not.
export function toStore(name = "Store") {
  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  fireEvent.click(screen.getByRole("option", { name }));
}

// Entered, Cowork's own menu takes the column under its name.
export const spaceMenu = () =>
  screen.queryByRole("navigation", { name: "Menu" }) ??
  screen.queryByRole("navigation", { name: "Cowork" }) ??
  screen.getByRole("navigation", { name: "Settings" });

// Comes back to the column's menu, where a screen's own is entered.
export function leaveMenu() {
  const back = screen.queryByRole("button", { name: "Back" });
  if (back?.hasAttribute("data-back")) fireEvent.click(back);
}

// Opens a menu from its row in the column; a row
// already shown is left as it is, since a click on it folds its list.
export function toMenu(name: string) {
  const entered = !screen.queryByRole("navigation", { name: "Menu" });
  if (entered && name === "Cowork") return;
  leaveMenu();
  const row = within(spaceMenu())
    .getAllByRole("button", { name })
    .find((one) => one.hasAttribute("data-row"));
  if (!row) throw new Error(`no row ${name} in the menu`);
  if (row.getAttribute("aria-current") !== "page") fireEvent.click(row);
}

// Goes to the list of teams, or to the organization's bots.
export async function toTeamsList(kind: "Teams" | "Bots") {
  if (kind === "Bots") {
    fireEvent.keyDown(window, { key: "k", ctrlKey: true });
    fireEvent.click(
      await screen.findByRole("option", { name: "Organization bots" }),
    );
    return;
  }
  await screen.findByRole("heading", { name: /^Teams/ });
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "List" }), {
    button: 0,
  });
}

// Goes from the list of teams to the people, through a person's row.
export async function toPeople(name: string) {
  await toTeamsList("Teams");
  fireEvent.keyDown(
    await screen.findByRole("button", { name: `Actions for ${name}` }),
    { key: "Enter" },
  );
  fireEvent.click(screen.getByRole("menuitem", { name: "Show in list" }));
}

// Chooses an organization from the column's top.
export function toOrg(name: string) {
  fireEvent.keyDown(
    screen.getByRole("button", { name: /switch organization$/ }),
    { key: "Enter" },
  );
  fireEvent.click(screen.getByRole("menuitem", { name }));
}
