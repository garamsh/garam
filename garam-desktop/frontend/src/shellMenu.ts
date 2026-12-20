import type { Word } from "./messages.en";

// The screens a space's tabs open, as its menu names them.
export type MenuKey =
  "chat" | "cowork" | "products" | "bots" | "people" | "inbox" | "admin";

export const MENU_WORDS: Record<MenuKey, Word> = {
  chat: "menu.chat",
  cowork: "menu.cowork",
  products: "menu.products",
  bots: "menu.bots",
  people: "menu.people",
  inbox: "menu.inbox",
  admin: "menu.admin",
};

// The person's own space is the empty id, as the core names it; the
// organizations' are their ids.
export const YOU = "";

// The desktop's own four, on top of every space's menu (menu A): the
// rest of an organization's stands under a rule.
export const DESKTOP: readonly MenuKey[] = ["chat", "inbox", "cowork", "bots"];

// The menus whose screen keeps a list, which folds out under the
// menu's row; the others open straight onto their screen.
export const NESTS: ReadonlySet<MenuKey> = new Set([
  "chat",
  "cowork",
  "bots",
  "people",
  "admin",
]);

// The menu of a space: the desktop's four, then, in an organization,
// Products and People, with Admin where the person administers it.
// Chat is the one way to the chats (garam#3189, B3). Documents is no
// screen: its documents are pages and drawers in Cowork (ADR-0300).
export function menuOf(space: string, admin: boolean): MenuKey[] {
  if (space === YOU) return [...DESKTOP];
  const own: MenuKey[] = [...DESKTOP, "products", "people"];
  return admin ? [...own, "admin"] : own;
}
