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

// The menu of a space (mockup 14): the person's own is Chat, Inbox,
// Cowork and Bots; an organization's is Chat, Cowork, Products, Bots
// and People, with Admin where the person administers it. Its Chat is
// the bots the person runs that it registered, and the menu is the one
// way to the chats (garam#3189, B3). Documents is no screen: its
// documents are pages and drawers in Cowork (ADR-0300).
export function menuOf(space: string, admin: boolean): MenuKey[] {
  if (space === YOU) return ["chat", "inbox", "cowork", "bots"];
  const own: MenuKey[] = ["chat", "cowork", "products", "bots", "people"];
  return admin ? [...own, "admin"] : own;
}
