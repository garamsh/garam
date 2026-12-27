import {
  type RefObject,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { cn } from "../../lib/class-names";
import { caretOffset, rangeOf } from "../editor/caret";
import { bodyOffset, drawnPlace, shifted } from "../editor/cursor-place";
import { layOut } from "../editor/markdown";
import type { Block } from "../port/model";
import type { PageCursor } from "../port/port";

export interface People {
  cursors: PageCursor[];
  // The body the cursors' positions are in.
  body: string;
  place: (at: number | null, body: string) => void;
}

export type DrawnCursor = PageCursor & { drawn: number };

// The other people of a page by the line each is in, and the telling of
// where the person's own caret is while they are in a line of it.
export function usePeople(
  people: People | undefined,
  blocks: Block[],
  titleOf: (id: string) => string | undefined,
  rows: RefObject<Map<string, HTMLElement | null>>,
  readOnly: boolean,
): Map<string, DrawnCursor[]> {
  const out = new Map<string, DrawnCursor[]>();
  const laid = () => layOut(blocks, (id) => titleOf(id) ?? "");
  if (people?.cursors.length) {
    const { markdown, lines } = laid();
    for (const cursor of people.cursors) {
      const at = shifted(people.body, markdown, cursor.at);
      const place = drawnPlace(lines, at);
      if (!place) continue;
      out.set(place.id, [
        ...(out.get(place.id) ?? []),
        { ...cursor, drawn: place.drawn },
      ]);
    }
  }
  // Read by the listeners below, which stay as the page changes.
  const now = useRef<() => void>(() => {});
  const place = readOnly ? undefined : people?.place;
  useLayoutEffect(() => {
    now.current = () => {
      if (!place) return;
      const focused = document.activeElement;
      const row = [...rows.current].find(([, el]) => el && el === focused);
      const { markdown, lines } = laid();
      const line = row && lines.find((l) => l.block.id === row[0]);
      place(
        line && document.hasFocus()
          ? bodyOffset(line, caretOffset(row[1]!))
          : null,
        markdown,
      );
    };
  });
  useEffect(() => {
    if (!place) return;
    // After the focus has moved, and the line has what was typed.
    let timer: ReturnType<typeof setTimeout> | undefined;
    const moved = () => {
      clearTimeout(timer);
      timer = setTimeout(() => now.current(), 0);
    };
    const events = ["selectionchange", "focusin", "focusout", "input"];
    for (const event of events) document.addEventListener(event, moved);
    window.addEventListener("blur", moved);
    window.addEventListener("focus", moved);
    return () => {
      clearTimeout(timer);
      for (const event of events) document.removeEventListener(event, moved);
      window.removeEventListener("blur", moved);
      window.removeEventListener("focus", moved);
      place(null, "");
    };
  }, [place]);
  return out;
}

// Spelled out, since a class made of parts is in no style sheet.
const COLORS = [
  "border-who-1 [&>span]:bg-who-1",
  "border-who-2 [&>span]:bg-who-2",
  "border-who-3 [&>span]:bg-who-3",
  "border-who-4 [&>span]:bg-who-4",
  "border-who-5 [&>span]:bg-who-5",
  "border-who-6 [&>span]:bg-who-6",
];

// Another person's caret: a line at their place in the text and their
// name above it.
export function PersonCursor({
  name,
  color,
  drawn,
  text,
  at,
}: {
  name: string;
  color: number;
  drawn: number;
  // What the line says, which moves the place as it changes.
  text: string;
  // Gives the line's own text, once it is on the screen.
  at: () => HTMLElement | null;
}) {
  const mark = useRef<HTMLSpanElement>(null);
  const [pos, setPos] = useState<{
    left: number;
    top: number;
    height: number;
  } | null>(null);
  const measure = useRef(() => {});
  useLayoutEffect(() => {
    measure.current = () => {
      const row = mark.current?.parentElement;
      if (!row) return;
      const box = row.getBoundingClientRect();
      const host = at() ?? row;
      const end =
        host === row
          ? undefined
          : rangeOf(host, drawn, drawn).getClientRects?.()[0];
      const start = host.getBoundingClientRect();
      const height =
        end?.height || parseFloat(getComputedStyle(host).lineHeight) || 24;
      setPos({
        left: Math.round((end?.left ?? start.left) - box.left),
        top: Math.round((end?.top ?? start.top) - box.top),
        height: Math.round(height),
      });
    };
    measure.current();
  }, [at, drawn, text]);
  useEffect(() => {
    const row = mark.current?.parentElement;
    if (!row || typeof ResizeObserver === "undefined") return;
    const seen = new ResizeObserver(() => measure.current());
    seen.observe(row);
    return () => seen.disconnect();
  }, []);
  return (
    <span
      ref={mark}
      data-person
      style={pos ?? { visibility: "hidden" }}
      className={cn(
        "pointer-events-none absolute z-10 border-l-2",
        COLORS[color % COLORS.length],
      )}
    >
      <span className="absolute bottom-full -left-0.5 rounded px-1.5 text-xs leading-4.5 whitespace-nowrap text-white">
        {name}
      </span>
    </span>
  );
}
