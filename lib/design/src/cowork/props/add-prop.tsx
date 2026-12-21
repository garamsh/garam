import { CheckIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../../lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { useT } from "../env/env";
import type { Kind } from "../port/model";
import { KINDS, kindFromName } from "./kinds";

// A property added by its name. Its kind is guessed from the name and
// shown beside it, to change before it is made: a property's kind is
// kept for good once made (ADR-0363 decision 4).
export function AddProp({
  add,
  className,
}: {
  add: (name: string, kind: Kind) => void;
  className?: string;
}) {
  const { t } = useT();
  const [naming, setNaming] = useState(false);
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<Kind | null>(null);
  const kind = picked ?? kindFromName(name);
  const finish = (keep: boolean) => {
    if (keep && name.trim()) add(name.trim(), kind);
    setNaming(false);
    setName("");
    setPicked(null);
  };
  if (naming)
    return (
      <span className={cn("flex items-center gap-1", className)}>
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
            if (!e.relatedTarget?.closest("[data-kind-pick]")) finish(true);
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
  return (
    <button
      type="button"
      onClick={() => setNaming(true)}
      className={cn(
        "flex h-7 items-center gap-1 rounded px-1.5 text-sm text-muted-foreground hover:bg-muted/70 hover:text-foreground touch:h-11",
        className,
      )}
    >
      + {t("addProperty")}
    </button>
  );
}
