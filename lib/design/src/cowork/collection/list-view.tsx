import { FileIcon, GripVerticalIcon } from "lucide-react";

import { cn } from "../../lib/class-names";
import { useDesign } from "../env/env";
import { reveal } from "../env/design";
import { sizeOf } from "../files/size";
import { ValueText } from "../props/value-text";
import type { ViewProps } from "./actions";
import { RowMenu } from "./row-menu";
import { lineClass, NewRow, Title, useDropLine } from "./rows";

export function ListView({
  page,
  children,
  counts,
  actions,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
  sorted,
  ends,
}: ViewProps) {
  const design = useDesign();
  const sheet = page.sheet;
  const { over, setOver, onOver } = useDropLine();
  const drop = () => {
    if (drag?.kind === "row" && over) {
      const at = children.findIndex((c) => c.id === over.id);
      const before = over.after ? (children[at + 1]?.id ?? null) : over.id;
      if (before !== drag.id) actions.movePage(drag.id, before);
    }
    setOver(null);
    setDrag(null);
  };
  return (
    <div className="flex flex-col">
      {children.map((c) => (
        <div
          key={c.id}
          onDragOver={(e) => drag?.kind === "row" && onOver(e, c.id)}
          onDrop={drop}
          className={cn(
            "group/row relative flex h-9 items-center gap-3 border-b border-border/50 px-1 touch:h-12",
            drag?.id === c.id && "opacity-40",
            lineClass(over?.id === c.id, !!over?.after),
          )}
        >
          {!readOnly && !sorted && (
            <span
              draggable
              onDragStart={() => setDrag({ kind: "row", id: c.id })}
              className={cn(
                "absolute -left-6 cursor-grab text-muted-foreground",
                reveal(design, "row"),
              )}
            >
              <GripVerticalIcon className="size-4" />
            </span>
          )}
          {c.file && (
            <FileIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
          )}
          <Title
            actions={actions}
            item={c}
            editing={c.id === fresh}
            done={done}
            className="flex-1 self-stretch text-base"
          />
          <span className="flex shrink-0 items-center gap-3 text-sm text-muted-foreground">
            {sheet
              .filter((d) => c.values[d.id] !== undefined)
              .slice(0, 3)
              .map((d) => (
                <ValueText key={d.id} def={d} value={c.values[d.id]} />
              ))}
            {(counts[c.id] ?? 0) > 0 && (
              <span className="text-xs text-muted-foreground">
                {counts[c.id] ?? 0}
              </span>
            )}
            {c.file && <span className="text-xs">{sizeOf(c.file.size)}</span>}
          </span>
          <RowMenu item={c} actions={actions} readOnly={readOnly} />
        </div>
      ))}
      {!readOnly && ends && (
        <NewRow onClick={() => create()} className="mt-1" />
      )}
    </div>
  );
}
