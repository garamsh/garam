import { LightbulbIcon } from "lucide-react";
import { useLayoutEffect, useRef, type MouseEvent } from "react";

import { cn } from "../../../lib/class-names";
import { STYLE } from "../../blocks/kinds";
import { plain } from "../../editor/blocks";
import { safeHref } from "../../editor/caret";
import { drawnLines, isMark } from "../../editor/columns";
import { fromMarkdown } from "../../editor/markdown";
import { drawLine } from "../../editor/safe-html";
import { useEnv } from "../../env/env";
import type { Block } from "../../port/model";
import type { FileViewProps } from "../registry";
import { Rest, useStart } from "./start";

const MOST = 1024 * 1024;

// The number each line of a numbered list shows.
function numbered(blocks: Block[]) {
  let number = 0;
  return blocks.map((b) => {
    number = b.type === "number" ? number + 1 : 0;
    return { b, number };
  });
}

// One line's words, drawn as the editor draws them.
function Words({ html }: { html: string }) {
  const el = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => drawLine(el.current!, html), [html]);
  return <span ref={el} className="min-w-0 break-words" />;
}

function Table({ rows }: { rows: string[][] }) {
  return (
    <table className="my-2 w-full border-collapse text-left text-sm">
      <tbody>
        {rows.map((cells, r) => (
          <tr key={r} className="border-b border-border">
            {cells.map((html, c) => {
              const Cell = r === 0 ? "th" : "td";
              return (
                <Cell key={c} className="px-2 py-1 align-top">
                  <Words html={html} />
                </Cell>
              );
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

// The editor's own box, which here only shows what the file says.
function Box({ b }: { b: Block }) {
  return (
    <span className="flex h-[1.7rem] w-6 shrink-0 items-center justify-center self-start">
      <input
        type="checkbox"
        checked={!!b.checked}
        readOnly
        tabIndex={-1}
        aria-label={plain(b.text)}
        className="pointer-events-none size-4 accent-primary"
      />
    </span>
  );
}

function Line({ b, number }: { b: Block; number: number }) {
  if (b.type === "divider") return <hr className="my-3 border-border" />;
  if (b.type === "table") return <Table rows={b.rows ?? []} />;
  const mark =
    b.type === "number" ? `${number}.` : b.type === "bullet" ? "•" : "";
  return (
    <div
      className={cn(
        "flex gap-2",
        STYLE[b.type],
        b.type === "quote" && "border-l-[3px] border-foreground/70 pl-3",
        b.type === "note" && "rounded-row bg-brand/10 px-4 py-3",
      )}
    >
      {b.type === "note" && (
        <LightbulbIcon
          aria-hidden
          className="mt-1 size-4.5 shrink-0 text-brand"
        />
      )}
      {mark && <span className="w-5 shrink-0 text-center">{mark}</span>}
      {b.type === "todo" && <Box b={b} />}
      <Words html={b.text} />
    </div>
  );
}

export function Markdown({ file, port, large, fail }: FileViewProps) {
  const { openExternal } = useEnv();
  const start = useStart(port, file, MOST, fail);
  if (!start) return null;
  // A link leaves the app and never moves it: a file's words may name
  // any address.
  const follow = (e: MouseEvent) => {
    const a = (e.target as HTMLElement).closest("a");
    if (!a) return;
    e.preventDefault();
    const href = a.getAttribute("href") ?? "";
    if (!safeHref(href) || href.startsWith("#")) return;
    if (openExternal) openExternal(href);
    else open(href, "_blank", "noopener");
  };
  return (
    <>
      <div
        onClick={follow}
        tabIndex={0}
        aria-label={file.name}
        role="document"
        className={cn(
          // The first line is the file's top: a heading has no space over it.
          "overflow-auto rounded-md bg-muted/50 p-3 *:first:mt-0 [&_a]:underline [&_code]:font-mono",
          large ? "max-h-[70vh]" : "max-h-80",
        )}
      >
        {/* A file's columns are read one under another. */}
        {numbered(drawnLines(fromMarkdown(start.text, ""))).map(
          ({ b, number }) =>
            !isMark(b.type) &&
            b.type !== "collection" && (
              <Line key={b.id} b={b} number={number} />
            ),
        )}
      </div>
      <Rest cut={start.cut} />
    </>
  );
}
