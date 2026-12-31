import {
  type KeyboardEvent,
  type Ref,
  useCallback,
  useLayoutEffect,
  useRef,
} from "react";

import { cn } from "../../lib/class-names";
import { caretOffset, placeCaret, textLength } from "../editor/caret";
import { Editable } from "../editor/editable";
import { plain } from "../editor/blocks";
import type { Block } from "../port/model";

const ALIGNED: Record<string, string> = {
  ":-:": "text-center",
  "--:": "text-right",
};

// A table, written in cell by cell. Tab goes through the cells and
// Enter down a column, each making a row past the last one. A key that
// leaves the table, or acts on its whole line, is the page's.
export function TableBlock({
  b,
  readOnly,
  setRef,
  set,
  onLine,
}: {
  b: Block;
  readOnly: boolean;
  // Given the first cell: where the page's caret goes to the table.
  setRef: (el: HTMLDivElement | null) => void;
  set: (rows: string[][]) => void;
  onLine: (e: KeyboardEvent<HTMLDivElement>) => void;
}) {
  const rows = b.rows ?? [];
  const width = rows[0]?.length ?? 0;
  const table = useRef<HTMLTableElement>(null);
  const added = useRef<number | null>(null);
  const cell = useCallback(
    (at: number) =>
      table.current?.querySelectorAll<HTMLElement>("[role=textbox]")[at],
    [],
  );
  useLayoutEffect(() => {
    const at = added.current;
    const to = at === null ? undefined : cell(at);
    if (!to) return;
    added.current = null;
    placeCaret(to, "start");
  }, [rows.length, cell]);

  // Puts the caret in a cell, making a row for one past the last.
  const go = (at: number) => {
    const to = cell(at);
    if (to) return placeCaret(to, "end");
    if (readOnly) return;
    added.current = at;
    set([...rows, rows[0].map(() => "")]);
  };

  const onKey = (at: number, e: KeyboardEvent<HTMLDivElement>) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    const el = e.currentTarget;
    const plainKey = !e.ctrlKey && !e.metaKey && !e.altKey;
    if (e.key === "Tab" && plainKey) {
      // Shift+Tab in the first cell leaves the table as it does a line.
      if (e.shiftKey && at === 0) return;
      e.preventDefault();
      go(at + (e.shiftKey ? -1 : 1));
    } else if (e.key === "Enter" && plainKey) {
      // A cell is one line: there is no break to put in it.
      e.preventDefault();
      if (!e.shiftKey) go(at + width);
    } else if (e.key === "ArrowUp" && plainKey && !e.shiftKey) {
      if (at < width) return onLine(e);
      if (caretOffset(el) !== 0) return;
      e.preventDefault();
      go(at - width);
    } else if (e.key === "ArrowDown" && plainKey && !e.shiftKey) {
      if (at >= (rows.length - 1) * width) return onLine(e);
      if (caretOffset(el) !== textLength(el)) return;
      e.preventDefault();
      go(at + width);
    } else if (e.key !== "Enter" && e.key !== "Backspace") onLine(e);
  };

  const line = (cells: string[], r: number) =>
    cells.map((html, c) => {
      const Cell = r === 0 ? "th" : "td";
      const at = r * width + c;
      return (
        <Cell
          key={c}
          className={cn(
            "px-3 py-1.5 align-top",
            r === 0 && "font-semibold",
            ALIGNED[b.align?.[c] ?? ""],
          )}
        >
          <Editable
            // The selection's tools work on a line's words, and a
            // table's are not one line.
            bare
            ref={at === 0 ? (setRef as Ref<HTMLDivElement | null>) : undefined}
            readOnly={readOnly}
            html={html}
            label={`${plain(rows[0][c]) || c + 1}, ${r + 1}`}
            onChange={(next) =>
              set(
                rows.map((row, i) =>
                  i === r ? row.map((v, j) => (j === c ? next : v)) : row,
                ),
              )
            }
            onKeyDown={(e) => onKey(at, e)}
          />
        </Cell>
      );
    });

  return (
    <div className="my-2 overflow-x-auto rounded-lg border border-border">
      <table ref={table} className="w-full border-collapse text-left text-sm">
        <thead>
          <tr className="bg-muted/50">{line(rows[0], 0)}</tr>
        </thead>
        <tbody>
          {rows.slice(1).map((cells, i) => (
            <tr key={i} className="border-t border-border">
              {line(cells, i + 1)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
