import { createContext } from "react";

// Opens Settings > AI accounts at the card of the engine `harness`,
// from a screen that says a bot waits for a sign-in.
export const AccountsOpener = createContext<
  ((harness?: string) => void) | undefined
>(undefined);

// The row of Settings an engine's card is found by.
export const accountsRow = (harness: string) => `ai-${harness}`;
