import { GripVerticalIcon } from "lucide-react";
import type { DragEvent } from "react";

import { cn } from "../../lib/class-names";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { MARKDOWN_KEY } from "../editor/keys";
import { useDesign, useT } from "../env/env";
import { reveal } from "../env/design";
import type { Block, BlockType } from "../port/model";
import { TEXTUAL } from "./kinds";
import { keys } from "../../lib/keys";

// What a line's hover (or focus, or a touch screen) shows at its left:
// + adds a line with the commands open, and the handle drags the line
// or, clicked, opens what else can be done to it.
export function RowHandles({
  b,
  menuOpen,
  setMenuOpen,
  backToLine,
  first,
  last,
  move,
  column,
  toColumn,
  turn,
  remove,
  onDragStart,
  top,
}: {
  b: Block;
  menuOpen: boolean;
  setMenuOpen: (on: boolean) => void;
  backToLine: () => void;
  first: boolean;
  last: boolean;
  move: (by: -1 | 1) => void;
  // The column the line stands in, of how many.
  column?: { at: number; of: number };
  toColumn: (by: -1 | 1) => void;
  turn: (type: BlockType, tick?: boolean) => void;
  remove: () => void;
  onDragStart: (e: DragEvent) => void;
  top: string;
}) {
  const { t } = useT();
  const design = useDesign();
  const target =
    "flex size-6 items-center justify-center rounded hover:bg-muted hover:text-foreground touch:size-11";
  return (
    <div
      className={cn(
        // One handle: left of the line under a pointer, and on its
        // right on a touch screen, clear of the column at the left.
        "absolute top-1 -left-7 flex items-center text-muted-foreground touch:-top-2 touch:right-0 touch:left-auto",
        // A bot's own line is not a line of the page: on a touch screen,
        // where handles always show, it has none once the bot is asked.
        b.type === "bot" && b.bot?.state !== "asking" && "touch:hidden",
        reveal(design, "row"),
        top,
      )}
      contentEditable={false}
    >
      {/* The handle drags the line and, clicked, opens its menu. The
          menu's own trigger only anchors it: a trigger opens on the
          press and cancels it, which would stop the drag that starts
          from the same press. */}
      <button
        type="button"
        draggable
        tabIndex={-1}
        aria-label={t("lineMenu")}
        aria-haspopup="menu"
        aria-expanded={menuOpen}
        aria-keyshortcuts="Control+/"
        title={t("dragToMove")}
        onClick={() => setMenuOpen(!menuOpen)}
        onDragStart={onDragStart}
        className={cn(target, "cursor-grab active:cursor-grabbing")}
      >
        <GripVerticalIcon className="size-4" />
      </button>
      <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
        <DropdownMenuTrigger
          tabIndex={-1}
          aria-hidden
          className="pointer-events-none absolute inset-0"
        />
        <DropdownMenuContent
          align="end"
          className="w-auto min-w-48"
          onCloseAutoFocus={(e) => {
            // Back to the line's words, not to the handle.
            e.preventDefault();
            backToLine();
          }}
        >
          <DropdownMenuItem disabled={first} onSelect={() => move(-1)}>
            {t("moveUp")}
            <DropdownMenuShortcut>{keys("Alt ↑")}</DropdownMenuShortcut>
          </DropdownMenuItem>
          <DropdownMenuItem disabled={last} onSelect={() => move(1)}>
            {t("moveDown")}
            <DropdownMenuShortcut>{keys("Alt ↓")}</DropdownMenuShortcut>
          </DropdownMenuItem>
          {column && (
            <>
              <DropdownMenuItem
                disabled={column.at === 0}
                onSelect={() => toColumn(-1)}
              >
                {t("toLeftColumn")}
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={column.at === column.of - 1}
                onSelect={() => toColumn(1)}
              >
                {t("toRightColumn")}
              </DropdownMenuItem>
            </>
          )}
          {TEXTUAL.includes(b.type) && (
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>{t("turnInto")}</DropdownMenuSubTrigger>
              <DropdownMenuSubContent>
                {TEXTUAL.map((type) => (
                  <DropdownMenuItem key={type} onSelect={() => turn(type)}>
                    {t(`block.${type}` as "block.p")}
                    {MARKDOWN_KEY[type] && (
                      <DropdownMenuShortcut className="pl-6">
                        {MARKDOWN_KEY[type]}
                      </DropdownMenuShortcut>
                    )}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          )}
          {b.type === "todo" && (
            <DropdownMenuItem onSelect={() => turn("todo", true)}>
              {t(b.checked ? "todo.untick" : "todo.tick")}
              <DropdownMenuShortcut>{keys("Ctrl Enter")}</DropdownMenuShortcut>
            </DropdownMenuItem>
          )}
          <DropdownMenuSeparator />
          <DropdownMenuItem variant="destructive" onSelect={remove}>
            {t("removeLine")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}
