"use client";

import { ListIcon, type LucideIcon, PaperclipIcon } from "lucide-react";
import {
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
  useState,
} from "react";

import { cn } from "../../lib/class-names";
import { MenuEntry, MenuGroup } from "../../menu/entry";
import type { MenuPlace } from "../../menu/place";
import { LitAbove } from "../tree/lit-above";

export interface CoworkMenuWords {
  recent: string;
  favorites: string;
  pages: string;
  untitled: string;
}

/** A page the person keeps at hand. */
export interface Favorite extends MenuPlace {
  id: string;
  icon: LucideIcon;
  title: string;
  current?: boolean;
}

/** A screen of Cowork's own, and whether it is the one shown. */
export interface CoworkScreen extends MenuPlace {
  current?: boolean;
}

/**
 * What the menu holds once Cowork is entered (ADR-0423): the pages
 * changed last, the files, the person's favorites and the tree. The way
 * back, the new page and the search stand above it, in the menu's frame.
 */
export function CoworkMenu({
  words,
  recent,
  files,
  favorites,
  sectioned,
  children,
}: {
  words: CoworkMenuWords;
  recent: CoworkScreen;
  /** None where the app has no screen of the files. */
  files?: CoworkScreen & { label: string };
  favorites: readonly Favorite[];
  /** The tree draws its own title lines, so the menu adds none. */
  sectioned?: boolean;
  /** The tree of pages. */
  children: ReactNode;
}) {
  // A page kept at hand stands in the tree too, and one row is lit: the
  // one it was opened from, the tree's where that is not known.
  const open = favorites.find((one) => one.current)?.id ?? null;
  const [from, setFrom] = useState<string | null>(null);
  const [seen, setSeen] = useState(open);
  if (seen !== open) {
    setSeen(open);
    if (from !== open) setFrom(null);
  }
  const above = from === open ? open : null;
  const fromTree = (event: MouseEvent | KeyboardEvent) => {
    if ("key" in event && event.key !== "Enter" && event.key !== " ") return;
    const row = (event.target as Element).closest("[data-tree-row]");
    if (row?.getAttribute("data-tree-row") === from) setFrom(null);
  };
  const tree = (
    <div onClickCapture={fromTree} onKeyDownCapture={fromTree}>
      <LitAbove.Provider value={above}>{children}</LitAbove.Provider>
    </div>
  );
  const rows = favorites.map(({ id, title, current, ...one }) => (
    <MenuEntry
      key={id}
      {...one}
      current={current && above === id}
      label={title || words.untitled}
      page
      onPick={() => setFrom(id)}
    />
  ));
  return (
    <div className={cn("flex flex-col", !sectioned && "gap-3")}>
      <ul>
        <MenuEntry {...recent} icon={ListIcon} label={words.recent} />
        {files && <MenuEntry {...files} icon={PaperclipIcon} />}
      </ul>
      {favorites.length > 0 && (
        <div>
          {sectioned ? (
            // A title line like those of the tree's parts under it.
            <>
              <p
                aria-hidden
                className="mt-3 flex min-h-8 items-center px-3 text-xs font-[550] text-muted-foreground select-none"
              >
                {words.favorites}
              </p>
              <ul aria-label={words.favorites} className="flex flex-col">
                {rows}
              </ul>
            </>
          ) : (
            <MenuGroup label={words.favorites}>{rows}</MenuGroup>
          )}
        </div>
      )}
      {sectioned ? (
        tree
      ) : (
        <section
          aria-label={words.pages}
          className={favorites.length > 0 ? "mt-0.5" : undefined}
        >
          <h2 className="px-3 pt-1 pb-1.5 text-xs leading-snug font-normal text-muted-foreground">
            {words.pages}
          </h2>
          {tree}
        </section>
      )}
    </div>
  );
}
