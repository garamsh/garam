import { createContext } from "react";

/**
 * The page a row above the tree is lit for, so that the tree does not
 * light it a second time.
 */
export const LitAbove = createContext<string | null>(null);
