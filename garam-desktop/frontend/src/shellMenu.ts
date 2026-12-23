import type { MenuKey } from "@garam/design/menu/space-menu";

// The screens a menu's row opens (ADR-0398), and the words that name them.
export { MENU_WORDS, type MenuKey } from "@garam/design/menu/space-menu";

// The space of a screen that belongs to no organization, as the core
// names the person's own: the screens of the menu's upper group,
// Settings and the Store. The organizations' are their ids.
export const YOU = "";

// The menu's upper group: the person's own, the same whichever
// organization is chosen.
export const UPPER: readonly MenuKey[] = ["chat", "inbox", "bots", "documents"];

// The lower group: the chosen organization's.
export const LOWER: readonly MenuKey[] = ["teams", "cowork", "admin"];

// The menus whose screen keeps a list, which folds out under the
// menu's row; the others open straight onto their screen. Manage keeps
// one only for whoever administers the organization.
export const NESTS: ReadonlySet<MenuKey> = new Set([
  "chat",
  "bots",
  "documents",
  "teams",
  "cowork",
  "admin",
]);

// The menu: the person's four, and under them the organization's three
// where the person is in one.
export function menuOf(inOrganization: boolean): MenuKey[] {
  return inOrganization ? [...UPPER, ...LOWER] : [...UPPER];
}
