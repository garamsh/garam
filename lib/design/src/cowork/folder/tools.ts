import { createContext } from "react";

// Where a folder's buttons stand: beside its title, where the page puts
// a place for them.
export const ToolsSlot = createContext<HTMLElement | null>(null);
