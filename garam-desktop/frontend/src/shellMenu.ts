import type { Word } from "./messages.en";

// What a space's menu names, in the order it lists them.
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

// The menu of a space. Inbox is the person's alone; People is every
// member's, and Admin is listed where the person administers the
// organization.
export function menuOf(space: string, admin: boolean): MenuKey[] {
  if (space === YOU) return ["chat", "cowork", "documents", "bots", "inbox"];
  const own: MenuKey[] = [
    "chat",
    "cowork",
    "documents",
    "products",
    "bots",
    "people",
  ];
  return admin ? [...own, "admin"] : own;
}
