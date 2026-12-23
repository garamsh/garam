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

// Goes to the list of teams, or from it to the organization's bots.
export async function toTeamsList(kind: "Teams" | "Bots") {
  await screen.findByRole("heading", { name: /^Teams/ });
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "List" }), {
    button: 0,
  });
  if (kind === "Teams") return;
  fireEvent.click(await screen.findByRole("button", { name: "All bots" }));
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
    screen.getByRole("button", { name: "Switch organization" }),
    { key: "Enter" },
  );
  fireEvent.click(screen.getByRole("menuitem", { name }));
}
