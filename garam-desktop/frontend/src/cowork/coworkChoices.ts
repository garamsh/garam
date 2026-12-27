import type { SortStore } from "@garam/design/cowork/collection/use-shown-sort";
import type { LayoutStore } from "@garam/design/cowork/folder/use-layout";
import type { WideStore } from "@garam/design/cowork/page/use-wide";
import type { ViewSort } from "@garam/design/cowork/port/model";

import { SORTS } from "./coworkModel";

// The person's choices of how a page shows the pages inside, kept on
// this PC. A sheet has no list layout, so a list the person makes the
// page open with is kept here.
export interface ViewChoice {
  view?: "list";
  group?: string;
  dateProp?: string;
  columns?: string[];
}

// What the person chose for the pages of one space, kept on this PC
// for whose sign-in reads it.
export function keptChoices(account: string, space: string) {
  const key = (id: string) =>
    `garam-desktop:cowork-view:${account}:${space}:${id}`;
  const sortAt = (id: string) =>
    `garam-desktop:cowork-sort:${account}:${space}:${id}`;
  const layoutAt = (id: string) =>
    `garam-desktop:cowork-layout:${account}:${space}:${id}`;
  const wideAt = (id: string) =>
    `garam-desktop:cowork-wide:${account}:${space}:${id}`;

  const chosen = (id: string): ViewChoice => {
    try {
      return JSON.parse(window.localStorage.getItem(key(id)) ?? "{}");
    } catch {
      return {};
    }
  };

  return {
    chosen,
    choose: (id: string, choice: ViewChoice) => {
      try {
        window.localStorage.setItem(
          key(id),
          JSON.stringify({ ...chosen(id), ...choice }),
        );
      } catch {
        // The choice still applies until the screen closes.
      }
    },
    layouts: {
      read: (id: string) => {
        try {
          const kept = window.localStorage.getItem(layoutAt(id));
          return kept === "cards" || kept === "list" ? kept : undefined;
        } catch {
          return undefined;
        }
      },
      write: (id: string, layout: "cards" | "list") => {
        try {
          window.localStorage.setItem(layoutAt(id), layout);
        } catch {
          // The choice then lasts as long as the screen is open.
        }
      },
    } satisfies LayoutStore,
    widths: {
      read: (id: string) => {
        try {
          return window.localStorage.getItem(wideAt(id)) === "1";
        } catch {
          return false;
        }
      },
      write: (id: string, wide: boolean) => {
        try {
          if (wide) window.localStorage.setItem(wideAt(id), "1");
          else window.localStorage.removeItem(wideAt(id));
        } catch {
          // Not kept: it lasts while the screen is open.
        }
      },
    } satisfies WideStore,
    sorts: {
      read: (id: string) => {
        try {
          const kept = JSON.parse(
            window.localStorage.getItem(sortAt(id)) ?? "null",
          ) as ViewSort | null;
          if (!kept || !(kept.by === "order" || kept.by in SORTS))
            return undefined;
          return { by: kept.by, desc: kept.desc === true };
        } catch {
          return undefined;
        }
      },
      write: (id: string, sort: ViewSort) => {
        try {
          window.localStorage.setItem(sortAt(id), JSON.stringify(sort));
        } catch {
          // The order then lasts as long as the screen is open.
        }
      },
    } satisfies SortStore,
  };
}
