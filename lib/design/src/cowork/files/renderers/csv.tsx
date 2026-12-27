import { useMemo, useState } from "react";

import { cn } from "../../../lib/class-names";
import type { FileViewProps } from "../registry";
import { Rest, useStart } from "./start";

const MOST = 5 * 1024 * 1024;

// A row's height before one is measured, and how many are drawn past
// each edge of those in sight.
const ROW = 33;
const PAST = 10;
const SIGHT = 640;

// The records of a CSV text (RFC 4180): a quoted field may hold commas,
// quotes written twice and line breaks.
export function parseCsv(text: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = "";
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c !== '"') field += c;
      else if (text[i + 1] === '"') field += text[++i];
      else quoted = false;
    } else if (c === '"' && field === "") quoted = true;
    else if (c === ",") {
      row.push(field);
      field = "";
    } else if (c === "\n" || c === "\r") {
      if (c === "\r" && text[i + 1] === "\n") i++;
      rows.push([...row, field]);
      row = [];
      field = "";
    } else field += c;
  }
  if (field !== "" || row.length) rows.push([...row, field]);
  return rows;
}

export function Csv({ file, port, large, fail }: FileViewProps) {
  const start = useStart(port, file, MOST, fail);
  const [top, setTop] = useState(0);
  const [height, setHeight] = useState(ROW);
  const [sight, setSight] = useState(SIGHT);
  const rows = useMemo(() => {
    if (!start) return [];
    const all = parseCsv(start.text);
    // The last record read in part is no record.
    return start.cut ? all.slice(0, -1) : all;
  }, [start]);
  const columns = useMemo(
    () => rows.reduce((most, r) => Math.max(most, r.length), 0),
    [rows],
  );
  if (!start) return null;
  const [head = [], ...body] = rows;
  const first = Math.max(0, Math.floor(top / height) - PAST);
  const shown = body.slice(first, first + Math.ceil(sight / height) + 2 * PAST);
  // Drawn as the table of a page is (collection/table-view.tsx).
  const cell = "h-8 w-40 truncate px-1.5 text-left whitespace-nowrap";
  const cells = Array.from({ length: columns }, (_, i) => i);
  // Holds the place of the rows not drawn.
  const gap = (count: number) =>
    count > 0 && (
      <tr aria-hidden style={{ height: count * height }}>
        <td colSpan={columns} />
      </tr>
    );
  return (
    <>
      <div
        tabIndex={0}
        aria-label={file.name}
        role="region"
        onScroll={(e) => {
          setTop(e.currentTarget.scrollTop);
          setSight(e.currentTarget.clientHeight || SIGHT);
        }}
        className={cn("overflow-auto", large ? "max-h-[70vh]" : "max-h-80")}
      >
        <table
          aria-rowcount={rows.length}
          className="w-max min-w-full table-fixed border-collapse text-sm"
        >
          <thead
            className={cn(
              "sticky top-0",
              large ? "bg-popover" : "bg-background",
            )}
          >
            <tr className="border-b border-border/70">
              {cells.map((i) => (
                <th
                  key={i}
                  className={cn(cell, "font-normal text-muted-foreground")}
                >
                  {head[i]}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {gap(first)}
            {shown.map((r, n) => (
              <tr
                key={first + n}
                aria-rowindex={first + n + 2}
                ref={
                  n === 0
                    ? (el) => {
                        if (el?.offsetHeight) setHeight(el.offsetHeight);
                      }
                    : undefined
                }
                className="border-b border-border/50"
              >
                {cells.map((i) => (
                  <td key={i} className={cell}>
                    {r[i]}
                  </td>
                ))}
              </tr>
            ))}
            {gap(body.length - first - shown.length)}
          </tbody>
        </table>
      </div>
      <Rest cut={start.cut} />
    </>
  );
}
