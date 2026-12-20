import { createContext, useContext } from "react";

import type { Design } from "./design";
import type { Page, Role } from "./model";

// What any screen may ask of the app around it.
export interface AppApi {
  design: Design;
  // Opens a page; the address follows, so Back returns.
  go: (id: string) => void;
  focusTitle: () => void;
  // Makes a page under a parent the way the design says: at once, or
  // after asking what kind it is.
  newPage: (parent: string | null, title?: string) => void;
  // Ctrl+K, choosing a page instead of going to it.
  pickPage: (then: (page: string | { title: string }) => void) => void;
  toast: (text: string, undo?: () => void) => void;
  // Whom the screens are shown as: the owner, or a member whose role
  // decides what they may change.
  viewer: string;
  // The viewer's role on a page, or the role the address forces.
  roleOn: (page: Page) => Role | null;
  // Hands a page to a bot, which then writes in it and says so in the
  // page's conversation.
  askBot: (pageId: string, who: string, ask: string) => void;
  // Opens a page's conversation beside it.
  openChat: (pageId: string) => void;
}

export const AppContext = createContext<AppApi | null>(null);

export function useApp(): AppApi {
  const app = useContext(AppContext);
  if (!app) throw new Error("useApp outside AppContext");
  return app;
}
