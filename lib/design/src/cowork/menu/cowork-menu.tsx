"use client";

import { ListIcon, type LucideIcon, PaperclipIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Place, type MenuPlace } from "../../menu/place";

export interface CoworkMenuWords {
  recent: string;
  files: string;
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

const ROW =
  "flex w-full items-center gap-2.5 rounded-md px-3 text-left text-sm text-sidebar-foreground transition-colors outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring aria-[current]:bg-sidebar-accent aria-[current]:text-sidebar-accent-foreground";

const LABEL = "px-3 pt-3.5 pb-1.5 text-xs text-muted-foreground";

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
  /** Absent in an app that has no screen of files. */
  files?: CoworkScreen;
  favorites: readonly Favorite[];
  /** The tree of pages. */
  children: ReactNode;
}) {
  const screen = (to: CoworkScreen, Icon: LucideIcon, name: string) => (
    <Place
      to={to}
      aria-current={to.current ? "page" : undefined}
      className={`${ROW} h-8.5 aria-[current]:font-semibold max-md:h-11`}
    >
      <Icon aria-hidden className="size-4 shrink-0" />
      <span className="truncate">{name}</span>
    </Place>
  );
  return (
    <div className="flex flex-col">
      <div className="flex flex-col gap-px">
        {screen(recent, ListIcon, words.recent)}
        {files && screen(files, PaperclipIcon, words.files)}
      </div>
      {favorites.length > 0 && (
        <section aria-label={words.favorites}>
          <h2 className={LABEL}>{words.favorites}</h2>
          <ul>
            {favorites.map(({ id, icon: Icon, title, current, ...to }) => (
              <li key={id}>
                <Place
                  to={to}
                  aria-current={current ? "page" : undefined}
                  className={`${ROW} h-8 max-md:h-11`}
                >
                  <Icon
                    aria-hidden
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                  <span className="truncate">{title || words.untitled}</span>
                </Place>
              </li>
            ))}
          </ul>
        </section>
      )}
      <section aria-label={words.pages}>
        <h2 className={LABEL}>{words.pages}</h2>
        {children}
      </section>
    </div>
  );
}
