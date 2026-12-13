import type { Word } from "./messages.en";

// The screens a space's tabs open: what its menu names, and Documents
// and an organization's Chat, which its menu no longer lists.
export type MenuKey =
  | "chat"
  | "cowork"
  | "documents"
  | "products"
  | "bots"
  | "people"
  | "inbox"
  | "admin";

export const MENU_WORDS: Record<MenuKey, Word> = {
  chat: "menu.chat",
  cowork: "menu.cowork",
  documents: "menu.documents",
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
// Cowork and Bots; an organization's is Cowork, Products, Bots and
// People, with Admin where the person administers it. Documents is no
// menu: Cowork's column opens it until its documents move into Cowork.
// An organization's Chat, the bots the person runs that it registered,
// is no menu either: the dock opens it.
export function menuOf(space: string, admin: boolean): MenuKey[] {
  if (space === YOU) return ["chat", "inbox", "cowork", "bots"];
  const own: MenuKey[] = ["cowork", "products", "bots", "people"];
  return admin ? [...own, "admin"] : own;
}
