import type { ReactNode } from "react";

import { cn } from "../lib/class-names";
import { SHOWN } from "./frame";

// One block of the profile: its name on the left, its lines beside it.
export function ProfileBlock({
  id,
  title,
  children,
}: {
  // The name looking through the settings leads here by.
  id?: string;
  title: string;
  children: ReactNode;
}) {
  return (
    <section
      aria-label={title}
      data-setting={id}
      tabIndex={id ? -1 : undefined}
      className={cn(
        "grid gap-x-4 border-t py-4 md:grid-cols-[12.5rem_minmax(0,1fr)]",
        SHOWN,
      )}
    >
      <h2 className="text-name leading-11 font-semibold">{title}</h2>
      <ul className="min-w-0 [&>li+li]:border-t [&>li+li]:border-border/70">
        {children}
      </ul>
    </section>
  );
}

// One line of a block: a mark, what it is, what is said of it and what
// can be done, in columns that line up down the block.
export function ProfileLine({
  id,
  mark,
  name,
  detail,
  children,
}: {
  id?: string;
  mark?: ReactNode;
  name: ReactNode;
  detail?: ReactNode;
  // The line's buttons.
  children?: ReactNode;
}) {
  return (
    <li
      data-setting={id}
      tabIndex={id ? -1 : undefined}
      className={cn(
        "flex min-h-11.5 flex-wrap items-center gap-x-3.5 gap-y-1 py-1 text-sm md:grid md:grid-cols-[1.625rem_minmax(0,1fr)_13.75rem_14.375rem]",
        SHOWN,
      )}
    >
      <span className="grid w-6.5 shrink-0 place-items-center text-muted-foreground [&>svg]:size-4.5">
        {mark}
      </span>
      <b className="min-w-0 font-semibold break-words">{name}</b>
      <span
        className={cn(
          "min-w-0 text-muted-foreground max-md:order-last max-md:basis-full max-md:pl-10",
          !detail && "max-md:hidden",
        )}
      >
        {detail}
      </span>
      <span className="ml-auto flex items-center justify-end gap-1.5">
        {children}
      </span>
    </li>
  );
}
