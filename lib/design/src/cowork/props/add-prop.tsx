import { CheckIcon } from "lucide-react";
import { useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { useT } from "../env/env";
import type { Kind, PropDef } from "../port/model";
import { KINDS, kindFromName } from "./kinds";

// A property added by its name. Its kind is guessed from the name and
// shown beside it, to change before it is made: a property's kind is
// kept for good once made (ADR-0363 decision 4).
//
// Where the page has properties without a value, they are offered first
// and a new one last.
export function AddProp({
  add,
  unset = [],
  take,
  className,
}: {
  // Absent where no new property may be defined. `away` says the name
  // was kept by going elsewhere.
  add?: (name: string, kind: Kind, away?: boolean) => void;
  unset?: PropDef[];
  // Takes up one of `unset`.
  take?: (prop: string) => void;
  className?: string;
}) {
  const { t } = useT();
  const [naming, setNaming] = useState(false);
  const next = useRef<(() => void) | null>(null);
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<Kind | null>(null);
  const kind = picked ?? kindFromName(name);
  const finish = (keep: boolean, away?: boolean) => {
    if (keep && name.trim()) {
      if (away) add?.(name.trim(), kind, true);
      else add?.(name.trim(), kind);
    }
    setNaming(false);
    setName("");
    setPicked(null);
  };
  if (naming)
    return (
      <span className="flex items-center gap-1">
        <input
          autoFocus
          value={name}
          placeholder={t("propertyName")}
          aria-label={t("propertyName")}
          className="h-7 w-36 rounded bg-muted/60 px-1.5 text-sm outline-none"
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return;
            if (e.key === "Enter") finish(true);
            if (e.key === "Escape") finish(false);
          }}
          onBlur={(e) => {
            if (!e.relatedTarget?.closest("[data-kind-pick]"))
              finish(true, true);
          }}
        />
        <DropdownMenu>
          <DropdownMenuTrigger
            data-kind-pick
            className="h-7 rounded px-1.5 text-xs text-muted-foreground hover:bg-muted"
          >
            {t(`kind.${kind}`)}
          </DropdownMenuTrigger>
          <DropdownMenuContent
            align="start"
            className="w-auto min-w-32"
            data-kind-pick
          >
            {KINDS.map((k) => (
              <DropdownMenuItem key={k} onSelect={() => setPicked(k)}>
                {t(`kind.${k}`)}
                {k === kind && <CheckIcon className="ml-auto size-4" />}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </span>
    );
  const look = cn(
    "flex min-h-7 items-center gap-1 rounded px-1.5 text-sm whitespace-nowrap text-muted-foreground hover:bg-muted/70 hover:text-foreground data-[state=open]:opacity-100 touch:min-h-11",
    className,
  );
  if (unset.length === 0)
    return (
      <button type="button" onClick={() => setNaming(true)} className={look}>
        + {t("addProperty")}
      </button>
    );
  return (
    <DropdownMenu>
      <DropdownMenuTrigger className={look}>
        + {t("addProperty")}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        className="w-auto min-w-44"
        onCloseAutoFocus={(e) => {
          // The menu holds the focus until it has closed, so what was
          // picked, which takes the focus itself, is done after.
          if (!next.current) return;
          e.preventDefault();
          next.current();
          next.current = null;
        }}
      >
        {unset.map((d) => (
          <DropdownMenuItem
            key={d.id}
            onSelect={() => {
              next.current = () => take?.(d.id);
            }}
          >
            {d.name}
          </DropdownMenuItem>
        ))}
        {add && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={() => {
                next.current = () => setNaming(true);
              }}
            >
              {t("newProperty")}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
