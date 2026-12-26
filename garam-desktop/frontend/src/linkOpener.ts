import { createContext } from "react";

// Opens an address in the person's browser or mail program. The window
// itself opens nothing outside it.
export const LinkOpener = createContext<(url: string) => void>(() => {});
