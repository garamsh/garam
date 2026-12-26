"use client";

import type { LucideIcon } from "lucide-react";
import type { KeyboardEvent, ReactNode } from "react";

import { cn } from "../lib/utils";
import { Place, type MenuPlace } from "./place";

// Up and Down walk the rows of the menu shown, round its ends.
export function walkRows(event: KeyboardEvent<HTMLElement>) {
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
  if (!step) return false;
  const rows = [
    ...(event.currentTarget
      .closest("nav")
      ?.querySelectorAll<HTMLElement>("[data-row]") ?? []),
  ];
  event.preventDefault();
  const at = rows.indexOf(event.currentTarget);
  rows[(at + step + rows.length) % rows.length]?.focus();
  return true;
}

// Rows of one kind under their name, as a screen's own menu has too.
export function MenuGroup({
  label,
  children,
}: {
  label: string;
  // MenuEntry rows, or the menu's own.
  children: ReactNode;
}) {
  return (
    <>
      <p
        aria-hidden
        className="px-3 pt-1 pb-1.5 text-caption leading-snug text-muted-foreground select-none"
      >
        {label}
      </p>
      <ul aria-label={label} className="flex flex-col">
        {children}
      </ul>
    </>
  );
}

// A row of a screen's own menu: its mark, its name, and where it leads.
export function MenuEntry({
  icon: Icon,
  label,
  current,
  page,
  ...to
}: MenuPlace & {
  icon: LucideIcon;
  label: string;
  current?: boolean;
  // A page kept at hand, as tall as a row of the tree under it.
  page?: boolean;
}) {
  return (
    <li>
      <Place
        to={to}
        data-row
        onKeyDown={walkRows}
        aria-current={current ? "page" : undefined}
        className={cn(
          "flex h-8.5 w-full items-center gap-2.5 rounded-md px-3 text-left text-sm transition-colors outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:h-11",
          page && "h-8",
          current &&
            "bg-sidebar-accent font-semibold text-sidebar-accent-foreground",
        )}
      >
        <Icon
          aria-hidden
          className={cn(
            "size-4 shrink-0",
            current ? "text-foreground" : "text-muted-foreground",
          )}
        />
        <span className="truncate">{label}</span>
      </Place>
    </li>
  );
}
