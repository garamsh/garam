"use client";

import { ListIcon, type LucideIcon, PaperclipIcon } from "lucide-react";
import type { ReactNode } from "react";

import { MenuEntry, MenuGroup } from "../../menu/entry";
import type { MenuPlace } from "../../menu/place";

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
  children,
}: {
  words: CoworkMenuWords;
  recent: CoworkScreen;
  /** None where the app has no screen of the files. */
  files?: CoworkScreen & { label: string };
  favorites: readonly Favorite[];
  /** The tree of pages. */
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-3">
      <ul>
        <MenuEntry {...recent} icon={ListIcon} label={words.recent} />
        {files && <MenuEntry {...files} icon={PaperclipIcon} />}
      </ul>
      {favorites.length > 0 && (
        <div>
          <MenuGroup label={words.favorites}>
            {favorites.map(({ id, title, ...one }) => (
              <MenuEntry
                key={id}
                {...one}
                label={title || words.untitled}
                page
              />
            ))}
          </MenuGroup>
        </div>
      )}
      <section
        aria-label={words.pages}
        className={favorites.length > 0 ? "mt-0.5" : undefined}
      >
        <h2 className="px-3 pt-1 pb-1.5 text-xs leading-snug font-normal text-muted-foreground">
          {words.pages}
        </h2>
        {children}
      </section>
    </div>
  );
}
