import { createContext, useContext, useMemo } from "react";

import { useStored } from "./stored";

export type StarKind = "chat" | "document" | "bot";

// One starred thing, under the name it had when it was starred.
export interface Star {
  kind: StarKind;
  // A participant's id, a document's id or a bot's name.
  id: string;
  name: string;
}

export interface Stars {
  all: Star[];
  starred: (kind: StarKind, id: string) => boolean;
  toggle: (star: Star) => void;
}

const same = (a: Star, kind: StarKind, id: string) =>
  a.kind === kind && a.id === id;

function parseStars(stored: unknown): Star[] {
  if (!Array.isArray(stored)) return [];
  return stored.filter(
    (one): one is Star =>
      ["chat", "document", "bot"].includes(one?.kind) &&
      typeof one.id === "string" &&
      typeof one.name === "string",
  );
}

export function useStoredStars(key: string | undefined): Stars {
  const [all, change] = useStored(key, parseStars);
  return useMemo(
    () => ({
      all,
      starred: (kind, id) => all.some((one) => same(one, kind, id)),
      toggle: (star) =>
        change((old) =>
          old.some((one) => same(one, star.kind, star.id))
            ? old.filter((one) => !same(one, star.kind, star.id))
            : [...old, star],
        ),
    }),
    [all, change],
  );
}

// A screen rendered outside the app has nowhere to keep a star.
export const StarsContext = createContext<Stars>({
  all: [],
  starred: () => false,
  toggle: () => {},
});

export const useStars = () => useContext(StarsContext);
