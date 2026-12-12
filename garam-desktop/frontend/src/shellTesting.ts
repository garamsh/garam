import { fireEvent, screen, within } from "@testing-library/react";

// Opens a menu of the space shown, from the column's menu: the column
// goes back to it first where it shows a list.
export function toMenu(name: string) {
  const back = screen.queryByRole("button", { name: /^Back to the .* menu$/ });
  if (back) fireEvent.click(back);
  // Admin sits under the list, at the bottom of the column.
  const list = within(screen.getByRole("list", { name: / menu$/ }));
  fireEvent.click(
    list.queryByRole("button", { name }) ??
      screen.getByRole("button", { name }),
  );
}
