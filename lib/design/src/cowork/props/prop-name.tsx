import { useState } from "react";

import { cn } from "../../lib/class-names";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { useT } from "../env/env";
import type { PropDef } from "../port/model";

// A property's name; a click opens what can be done to the property
// itself: rename it, change its kind, remove it. One every page has
// takes none of that, so it is its name alone.
export function PropName({
  def,
  rename,
  remove,
  className,
}: {
  def: PropDef;
  rename: (name: string) => void;
  remove: () => void;
  className?: string;
}) {
  const { t } = useT();
  const [renaming, setRenaming] = useState(false);
  if (def.builtin)
    return (
      <span
        className={cn(
          "flex h-7 min-w-0 items-center truncate px-1.5 text-sm text-muted-foreground",
          className,
        )}
      >
        {def.name}
      </span>
    );
  if (renaming)
    return (
      <input
        autoFocus
        defaultValue={def.name}
        aria-label={t("rename")}
        className="h-7 w-full rounded bg-muted/60 px-1.5 text-sm outline-none"
        onBlur={(e) => {
          if (e.target.value.trim()) rename(e.target.value.trim());
          setRenaming(false);
        }}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing || e.keyCode === 229) return;
          if (e.key === "Enter") e.currentTarget.blur();
          if (e.key === "Escape") setRenaming(false);
        }}
      />
    );
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className={cn(
          "flex h-7 min-w-0 items-center truncate rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted/70 touch:h-11 touch:min-w-11",
          className,
        )}
      >
        {def.name}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-auto min-w-44">
        <DropdownMenuItem onSelect={() => setRenaming(true)}>
          {t("rename")}
        </DropdownMenuItem>
        <p className="px-2 py-1 text-xs text-muted-foreground">
          {t(`kind.${def.kind}`)}
        </p>
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" onSelect={remove}>
          {t("removeProp")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
