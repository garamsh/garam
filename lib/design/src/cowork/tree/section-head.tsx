import { ChevronRightIcon, MoreHorizontalIcon, PlusIcon } from "lucide-react";
import type { HTMLAttributes, KeyboardEvent, ReactNode } from "react";

import { cn } from "../../lib/class-names";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { reveal } from "../env/design";
import { useDesign, useT } from "../env/env";
import { MenuEntries } from "../page/menu-entries";
import type { MenuEntry } from "../page/more";

const BUTTON =
  "flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted data-[state=open]:bg-muted data-[state=open]:text-foreground touch:size-11";

// The title line of a part of the menu: its name, what may be made in
// it behind +, and what may be done with it behind ⋯, which the right
// button and the menu key open too.
export function SectionHead({
  label,
  add,
  onAdd,
  addLabel,
  more,
  menu,
  setMenu,
  fold,
  className,
  onKeyDown,
  onOpen,
  ...row
}: Omit<HTMLAttributes<HTMLDivElement>, "onKeyDown"> & {
  label: ReactNode;
  // What + offers; with `onAdd` it is one thing, done at once. No + where
  // neither is given.
  add?: MenuEntry[];
  onAdd?: () => void;
  addLabel?: string;
  more?: MenuEntry[];
  // Which of the two menus is open.
  menu?: "add" | "more" | null;
  setMenu?: (menu: "add" | "more" | null) => void;
  // Given on a part that folds.
  fold?: { open: boolean; toggle: () => void };
  onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void;
  onOpen?: () => void;
}) {
  const { t } = useT();
  const design = useDesign();
  const trigger = (
    which: "add" | "more",
    name: string,
    icon: ReactNode,
    entries: MenuEntry[],
    quiet?: boolean,
  ) => (
    <DropdownMenu
      open={menu === which}
      onOpenChange={(on) => setMenu?.(on ? which : null)}
    >
      <DropdownMenuTrigger
        tabIndex={fold ? -1 : 0}
        data-more={which === "more" ? "" : undefined}
        aria-label={name}
        title={name}
        onClick={(e) => e.stopPropagation()}
        className={cn(BUTTON, quiet && !menu && reveal(design, "item"))}
      >
        {icon}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-auto min-w-45"
        onClick={(e) => e.stopPropagation()}
      >
        <MenuEntries entries={entries} roomy />
      </DropdownMenuContent>
    </DropdownMenu>
  );
  return (
    <div
      {...row}
      onClick={onOpen}
      onKeyDown={onKeyDown}
      className={cn(
        "group/item relative mt-3 flex min-h-8 items-center gap-1 rounded-lg pr-1 pl-3 text-xs font-[550] text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none touch:min-h-11",
        onOpen &&
          "cursor-pointer hover:bg-sidebar-accent hover:text-foreground has-data-[state=open]:bg-sidebar-accent has-data-[state=open]:text-foreground",
        className,
      )}
    >
      <span className="min-w-0 truncate">{label}</span>
      {fold && (
        <button
          type="button"
          tabIndex={-1}
          aria-hidden
          onClick={(e) => {
            e.stopPropagation();
            fold.toggle();
          }}
          className={cn(
            "flex size-5 shrink-0 items-center justify-center rounded hover:bg-muted",
            fold.open && reveal(design, "item"),
          )}
        >
          <ChevronRightIcon
            className={cn(
              "size-3.5 transition-transform duration-100",
              fold.open && "rotate-90",
            )}
          />
        </button>
      )}
      <span className="ml-auto flex shrink-0 gap-1">
        {more &&
          trigger(
            "more",
            t("pageMenu"),
            <MoreHorizontalIcon className="size-4" />,
            more,
            true,
          )}
        {add ? (
          trigger(
            "add",
            addLabel ?? t("make"),
            <PlusIcon className="size-4" />,
            add,
          )
        ) : onAdd ? (
          <button
            type="button"
            tabIndex={fold ? -1 : 0}
            aria-label={addLabel}
            title={addLabel}
            onClick={(e) => {
              e.stopPropagation();
              onAdd();
            }}
            className={BUTTON}
          >
            <PlusIcon className="size-4" />
          </button>
        ) : null}
      </span>
    </div>
  );
}
