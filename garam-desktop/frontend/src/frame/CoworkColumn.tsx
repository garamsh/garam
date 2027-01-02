import { MenuEntry } from "@garam/design/menu/entry";
import { MenuProvider } from "@garam/design/menu/env";
import { Trash2Icon } from "lucide-react";
import { useMemo } from "react";

import { useT } from "../i18n";

// Where each space's Cowork puts its part of the column.
export interface ColumnSlots {
  favorites: HTMLElement | null;
  mine: HTMLElement | null;
  ours: HTMLElement | null;
}

export const NO_SLOTS: ColumnSlots = {
  favorites: null,
  mine: null,
  ours: null,
};

// Cowork's list under the menu: the favorites where there are any, the
// person's documents, the organization's, and the trash.
export function CoworkColumn({
  slot,
  trash,
}: {
  // Told each element as it comes and goes.
  slot: Record<keyof ColumnSlots, (element: HTMLElement | null) => void>;
  trash: () => void;
}) {
  const t = useT();
  const env = useMemo(() => ({ t }), [t]);
  return (
    <div className="flex flex-col">
      <section
        aria-label={t("star.favorites")}
        // Nothing is said of favorites while there are none.
        className="hidden has-[li]:block"
      >
        <p
          aria-hidden
          className="mt-3 flex min-h-8 items-center px-3 text-xs font-[550] text-muted-foreground select-none"
        >
          {t("star.favorites")}
        </p>
        <ul ref={slot.favorites} className="flex flex-col" />
      </section>
      <div ref={slot.mine} />
      <div ref={slot.ours} />
      <MenuProvider env={env}>
        <ul className="mt-3">
          <MenuEntry
            icon={Trash2Icon}
            label={t("cowork.trash")}
            onSelect={trash}
          />
        </ul>
      </MenuProvider>
    </div>
  );
}
