import type { MenuKey } from "@garam/design/menu/space-menu";

// The screens a menu's row opens (ADR-0398), and the words that name them.
export { MENU_WORDS, type MenuKey } from "@garam/design/menu/space-menu";

// The space of a screen that belongs to no organization, as the core
// names the person's own: the screens of the menu's upper group,
// Settings and the Store. The organizations' are their ids.
export const YOU = "";

// The menu's upper group: the person's own, the same whichever
// organization is chosen.
export const UPPER: readonly MenuKey[] = [
  "chat",
  "inbox",
  "bots",
  "documents",
  "skills",
];

// The lower group: the chosen organization's.
export const LOWER: readonly MenuKey[] = ["teams", "tasks", "cowork"];

// The menus whose screen keeps a list, which folds out under the
// menu's row; the others open straight onto their screen.
export const NESTS: ReadonlySet<MenuKey> = new Set(["chat", "documents"]);

// The four menus of the new frame, the same in an organization and in
// none.
export const FRAME_MENU: readonly MenuKey[] = [
  "inbox",
  "chat",
  "teams",
  "cowork",
];

// The row of the new frame that a screen of the old menus stands under.
export function frameRow(menu: string): MenuKey | undefined {
  if (menu === "tasks" || menu === "documents" || menu === "cowork")
    return "cowork";
  if (menu === "bots" || menu === "skills" || menu === "teams") return "teams";
  return FRAME_MENU.find((one) => one === menu);
}

// The menu: the person's five, and under them the organization's three
// where the person is in one. In none, the tasks are the person's own
// and follow their five (ADR-0475).
export function menuOf(inOrganization: boolean): MenuKey[] {
  return inOrganization ? [...UPPER, ...LOWER] : [...UPPER, "tasks"];
}
