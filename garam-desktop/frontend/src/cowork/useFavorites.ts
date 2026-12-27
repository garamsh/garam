import { useCallback, useEffect, useState } from "react";

import type { CoworkCore, CoworkMenuState } from "../core/coworkCore";
import { useT } from "../i18n";
import { message } from "../lib/message";

// How the person's menu stands and the pages they marked there.
export function useFavorites({
  cowork,
  space,
  pins,
  write,
  setFailure,
}: {
  cowork: ReturnType<CoworkCore["coworkSpace"]>;
  // The organization's id, empty for the person's own space.
  space: string;
  // The pages pinned on this PC.
  pins?: string[];
  write: (work: Promise<unknown>) => unknown;
  setFailure: (failure: string) => void;
}) {
  const t = useT();
  // How the person's menu stands, absent until read: a change made
  // before that would replace a list not seen.
  const [menu, setMenu] = useState<CoworkMenuState>();
  const readMenu = useCallback(
    () =>
      cowork.pages
        .menu()
        .then(setMenu, (error: unknown) =>
          setFailure(t("cowork.readFailed", { reason: message(error, t) })),
        ),
    [cowork],
  );
  useEffect(() => void readMenu(), [readMenu]);
  const changeMenu = (change: Partial<CoworkMenuState>) => {
    if (!menu) return;
    setMenu({ ...menu, ...change });
    cowork.pages.changeMenu(change).catch((error: unknown) => {
      setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
      void readMenu();
    });
  };
  // An organization's favorites are the person's preferences there,
  // the pins of this PC until they have made their own.
  const favorites = (space === "" ? undefined : menu?.favorites) ?? pins ?? [];
  const setFavorite = (id: string, on: boolean) => {
    if (space === "") return void write(on ? cowork.pin(id) : cowork.unpin(id));
    const rest = favorites.filter((one) => one !== id);
    changeMenu({ favorites: on ? [...rest, id] : rest });
  };
  return { menu, changeMenu, favorites, setFavorite };
}
