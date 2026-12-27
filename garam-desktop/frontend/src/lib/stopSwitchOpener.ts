import { createContext } from "react";

// Goes to the stop switch's line in Settings, from a screen that says it
// is on; absent where there is no way there.
export const StopSwitchOpener = createContext<(() => void) | undefined>(
  undefined,
);
