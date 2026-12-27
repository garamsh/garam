import { PlusIcon } from "lucide-react";
import { type DragEvent, useState } from "react";

import { cn } from "../../lib/class-names";
import { Editable } from "../editor/editable";
import { useT } from "../env/env";
import type { Page } from "../port/model";
import type { CollectionActions } from "./actions";
import { useTitle } from "./use-title";

// A child's title, written where it is shown when it was just made.
export function Title({
  item,
  editing,
  done,
  actions,
  className,
}: {
  item: Page;
  editing: boolean;
  done: () => void;
  actions: Pick<CollectionActions, "go" | "setTitle">;
  className?: string;
}) {
  const { t } = useT();
  const draft = useTitle(item, actions.setTitle);
  if (editing)
    return (
      <Editable
        plain
        html={draft.title}
        label={t("untitled")}
        placeholder={t("untitled")}
        onChange={draft.write}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing || e.keyCode === 229) return;
          if (e.key === "Enter" || e.key === "Escape") {
            e.preventDefault();
            draft.leave();
            done();
          }
        }}
        ref={(el) => {
          if (el && document.activeElement !== el) {
            el.focus();
            el.addEventListener(
              "blur",
              () => {
                draft.leave();
                done();
              },
              { once: true },
            );
          }
        }}
        className={cn(
          "data-[empty=true]:before:content-[attr(data-placeholder)]",
          className,
        )}
      />
    );
  return (
    <button
      type="button"
      onClick={() => actions.go(item.id)}
      className={cn(
        "min-w-0 truncate text-left touch:min-h-11",
        !draft.title && "text-muted-foreground",
        className,
      )}
    >
      {draft.title || t("untitled")}
    </button>
  );
}

export function NewRow({
  onClick,
  label,
  className,
}: {
  onClick: () => void;
  // What it makes, where that is not a page.
  label?: string;
  className?: string;
}) {
  const { t } = useT();
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "flex h-8 w-full items-center gap-1.5 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted/60 hover:text-foreground touch:h-11",
        className,
      )}
    >
      <PlusIcon className="size-4" />
      {label ?? t("newPage")}
    </button>
  );
}

// Where a dragged row or card would land, read from the pointer.
export function useDropLine() {
  const [over, setOver] = useState<{ id: string; after: boolean } | null>(null);
  const onOver = (e: DragEvent, id: string) => {
    e.preventDefault();
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const after = e.clientY > box.top + box.height / 2;
    if (over?.id !== id || over.after !== after) setOver({ id, after });
  };
  return { over, setOver, onOver };
}

export const lineClass = (on: boolean, after: boolean) =>
  on
    ? after
      ? "shadow-[0_2px_0_0_var(--color-primary)]"
      : "shadow-[0_-2px_0_0_var(--color-primary)]"
    : "";
