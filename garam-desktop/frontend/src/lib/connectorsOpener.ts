import { createContext } from "react";

// Opens Settings > Connectors, where the owner's secrets are made.
export const ConnectorsOpener = createContext<(() => void) | undefined>(
  undefined,
);
