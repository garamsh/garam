import { useLayoutEffect, useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { useTyping } from "../editor/typing";
import { useName, useT } from "../env/env";

// The bot's cursor, as another person's would be: a line two pixels wide
// and one line of text high at the end of what it has written, and its
// name tag joined to that line's right, both moving with the text. In a
// table they stand in the cell being written. A tag with no room at its
// right goes under the line, and on a touch screen it never covers the
// handle at the line's right.
export function BotCursorTag({
  who,
  n,
  at,
  typed,
  leaving,
  table,
}: {
  who: string;
  n: number;
  // Gives the line's own text, once it is on the screen.
  at: () => HTMLDivElement | null;
  typed: number | undefined;
  leaving: boolean;
  table: boolean;
}) {
  const name = useName();
  const { t } = useT();
  const tag = useRef<HTMLSpanElement>(null);
  const ty = useTyping();
  const [pos, setPos] = useState<{
    left: number;
    top: number;
    height: number;
    tagLeft: number;
    tagTop: number;
    under: boolean;
  } | null>(null);
  useLayoutEffect(() => {
    const row = tag.current?.parentElement;
    if (!row) return setPos(null);
    // Where the words are: the line's own text, or the table's cell the
    // cursor is in (the last one where the table arrived whole).
    let host: HTMLElement | null = at();
    if (table) {
      const id = row.dataset.block ?? "";
      const cell = ty.cells[id];
      const trs = row.querySelectorAll("tr");
      const tr = trs[cell ? cell.row : trs.length - 1];
      const tds = tr?.children;
      host = (tds?.[cell ? cell.col : tds.length - 1] as HTMLElement) ?? null;
    }
    if (!host) return setPos(null);
    const box = row.getBoundingClientRect();
    const style = getComputedStyle(host);
    const lineHeight =
      parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.5;
    // The end of the text: after its last character.
    const walk = document.createTreeWalker(host, NodeFilter.SHOW_TEXT);
    let last: Node | null = null;
    while (walk.nextNode()) last = walk.currentNode;
    let x: number;
    let middle: number;
    const range = document.createRange();
    if (last) {
      range.setStart(last, last.textContent?.length ?? 0);
      range.collapse(true);
    }
    const rects = last ? range.getClientRects() : [];
    const end =
      rects[rects.length - 1] ??
      (last ? range.getBoundingClientRect() : undefined);
    if (end && end.height) {
      x = end.right;
      middle = end.top + end.height / 2;
    } else {
      // Nothing written yet: the start of the first line of the host.
      const start = host.getBoundingClientRect();
      x = start.left + parseFloat(style.paddingLeft);
      middle = start.top + parseFloat(style.paddingTop) + lineHeight / 2;
    }
    const left = Math.round(x - box.left) + 2;
    const top = Math.round(middle - lineHeight / 2 - box.top);
    const width = tag.current?.offsetWidth ?? 100;
    const touch =
      matchMedia("(pointer: coarse)").matches ||
      document.documentElement.dataset.touch !== undefined;
    const room = box.width - (touch ? 52 : 0);
    const under = left + 2 + width > room;
    setPos({
      left,
      top,
      height: Math.round(lineHeight),
      tagLeft: under ? Math.max(0, Math.min(left, room - width)) : left + 2,
      tagTop: under ? top + Math.round(lineHeight) : top,
      under,
    });
  }, [at, typed, table, leaving, ty.cells]);
  return (
    <>
      <span
        aria-hidden
        style={
          pos
            ? { left: pos.left, top: pos.top, height: pos.height }
            : { display: "none" }
        }
        className={cn(
          "bot-caret pointer-events-none absolute z-10 w-0.5 rounded-full bg-violet-500",
          leaving && "bot-tag-out",
        )}
      />
      <span
        ref={tag}
        aria-hidden
        style={
          pos
            ? { left: pos.tagLeft, top: pos.tagTop }
            : { visibility: "hidden" }
        }
        className={cn(
          "bot-tag pointer-events-none absolute z-10 max-w-[70%] truncate bg-violet-500 px-2 text-xs leading-5 whitespace-nowrap text-white",
          pos?.under
            ? "rounded-[4px_12px_12px_12px]"
            : "rounded-[0_12px_12px_12px]",
          leaving && "bot-tag-out",
        )}
      >
        {t("botCursor", { bot: name(who), n })}
      </span>
    </>
  );
}
