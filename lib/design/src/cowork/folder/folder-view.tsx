import { UploadIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../../lib/class-names";
import type { CollectionActions } from "../collection/actions";
import { useEnv } from "../env/env";
import type { Page } from "../port/model";
import { Card } from "./card";
import { KINDS, type Kind, kindOf } from "./kinds";

// What a folder holds, as cards under a choice of kinds.
export function Chips({
  items,
  picked,
  pick,
}: {
  items: Page[];
  picked: Kind | "all";
  pick: (kind: Kind | "all") => void;
}) {
  const { t } = useEnv();
  const held = KINDS.filter((k) => items.some((i) => kindOf(i) === k));
  if (!held.length) return null;
  return (
    <div
      role="group"
      aria-label={t("folder.filter")}
      className="flex min-w-0 flex-wrap items-center gap-2"
    >
      {(["all", ...held] as const).map((k) => (
        <button
          key={k}
          type="button"
          aria-pressed={picked === k}
          onClick={() => pick(k)}
          className={cn(
            "flex h-8 items-center rounded-full border px-4 text-sm touch:h-11",
            picked === k
              ? "border-foreground bg-foreground text-background"
              : "border-border text-muted-foreground hover:text-foreground",
          )}
        >
          {t(k === "all" ? "folder.kind.all" : `folder.kind.${k}`)}
        </button>
      ))}
    </div>
  );
}

// The kind a person picked, while the folder still holds one of it.
export function useKind(items: Page[]) {
  const [picked, pick] = useState<Kind | "all">("all");
  const kind =
    picked === "all" || items.some((i) => kindOf(i) === picked)
      ? picked
      : "all";
  return [kind, pick] as const;
}

export function Cards({
  items,
  counts,
  fresh,
  done,
  actions,
  readOnly,
  choose,
}: {
  items: Page[];
  // How many pages each of them holds, of those the person may read.
  counts: Record<string, number>;
  fresh?: string;
  done: () => void;
  actions: CollectionActions;
  readOnly: boolean;
  // Opens the file chooser; absent where no file is taken.
  choose?: () => void;
}) {
  const { t } = useEnv();
  if (!items.length && !choose) return null;
  return (
    <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] gap-5">
      {items.map((item) => (
        <Card
          key={item.id}
          item={item}
          holds={counts[item.id]}
          editing={fresh === item.id}
          done={done}
          actions={actions}
          readOnly={readOnly}
        />
      ))}
      {choose && (
        <li className="flex min-h-60">
          {/* Files let go here, as anywhere on the folder, come in. */}
          <button
            type="button"
            onClick={choose}
            className="flex w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border text-sm text-muted-foreground hover:bg-muted/40 hover:text-foreground touch:min-h-11"
          >
            <UploadIcon aria-hidden className="size-4" />
            {t("folder.dropHere")}
          </button>
        </li>
      )}
    </ul>
  );
}
