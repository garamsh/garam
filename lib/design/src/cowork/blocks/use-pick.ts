// Whole lines picked together. Each line is a field of its own, so a
// browser's selection ends at the line it began in: past it, the lines
// are picked by the page. Where the page is only read the lines are
// plain text, which the browser selects and copies across lines itself.
import {
  type KeyboardEvent,
  type RefObject,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { caretPointAt, focusAtEdge, placeCaret } from "../editor/caret";
import { fromMarkdown, toMarkdown } from "../editor/markdown";
import { plain } from "../editor/blocks";
import type { Block } from "../port/model";
import { moveLines } from "./move";

// What copied lines carry beside their text, so that they come back as
// the lines they were: their Markdown, read as any body is.
const LINES = "application/x-garam-lines";

export const pastedLines = (data: DataTransfer, by: string): Block[] => {
  if (![...data.types].includes(LINES)) return [];
  return fromMarkdown(data.getData(LINES), by);
};

// The lines as another app reads them.
function asText(lines: Block[], titleOf: (id: string) => string): string {
  let number = 0;
  return lines
    .map((b) => {
      number = b.type === "number" ? number + 1 : 0;
      const text = plain(b.text.replace(/<br\s*\/?>/g, "\n"));
      switch (b.type) {
        case "bullet":
          return `- ${text}`;
        case "number":
          return `${number}. ${text}`;
        case "todo":
          return `[${b.checked ? "x" : " "}] ${text}`;
        case "page":
          return titleOf(b.ref ?? "");
        case "table":
          return (b.rows ?? []).map((r) => r.map(plain).join("\t")).join("\n");
        case "file":
          return b.file?.name ?? "";
        case "divider":
          return "---";
        default:
          return text;
      }
    })
    .join("\n");
}

// Where a drag that picks lines may begin: in the words of a line, and
// in nothing a press does something else to.
const BEGINS = '[role="textbox"], table, hr';
const ITS_OWN = "a, button, input, label";

// A pointer held this near an edge of what scrolls goes on, a line at a
// time.
const EDGE_PX = 12;
const ON_MS = 80;

const scrollerOf = (el: Element | null): Element => {
  for (let at = el?.parentElement; at; at = at.parentElement)
    if (/auto|scroll/.test(getComputedStyle(at).overflowY)) return at;
  return document.documentElement;
};

const rowOf = (node: EventTarget | null) =>
  node instanceof Element ? node.closest<HTMLElement>("[data-block]") : null;

interface Pick {
  // The line it began at and the one it goes to.
  from: string;
  to: string;
  // Every line between, as it was picked: one that another person puts
  // among them later is not.
  ids: string[];
}

export function usePick({
  root,
  blocks,
  seen,
  readOnly,
  titleOf,
  change,
  remove,
}: {
  root: RefObject<HTMLDivElement | null>;
  blocks: Block[];
  // The lines that are drawn.
  seen: Block[];
  readOnly: boolean;
  titleOf: (id: string) => string;
  // Writes the lines as one change, which one Ctrl+Z takes back.
  change: (blocks: Block[]) => void;
  // Takes the lines out and puts the caret beside where they were.
  remove: (ids: string[]) => void;
}) {
  const [pick, setPick] = useState<Pick | null>(null);
  const lines = readOnly
    ? []
    : seen.filter((b) => pick?.ids.includes(b.id) ?? false);
  const ids = lines.map((b) => b.id);

  const field = (id: string) =>
    root.current?.querySelector<HTMLElement>(
      `[data-block="${CSS.escape(id)}"] [role="textbox"]`,
    ) ?? null;

  // The page has the keys while no line does.
  const holdKeys = () => {
    getSelection()?.removeAllRanges();
    root.current?.focus({ preventScroll: true });
  };
  const span = (from: string, to: string) => {
    const a = seen.findIndex((b) => b.id === from);
    const z = seen.findIndex((b) => b.id === to);
    if (a < 0 || z < 0) return;
    const between = seen.slice(Math.min(a, z), Math.max(a, z) + 1);
    holdKeys();
    if (pick?.from !== from || pick.to !== to)
      setPick({ from, to, ids: between.map((b) => b.id) });
  };
  const show = (id: string) =>
    root.current
      ?.querySelector(`[data-block="${CSS.escape(id)}"]`)
      ?.scrollIntoView?.({ block: "nearest" });
  const clear = () => setPick(null);

  // Goes one line on from a line, or from the end of what is picked.
  const step = (from: string, to: string, by: -1 | 1) => {
    const next = seen[seen.findIndex((b) => b.id === to) + by];
    if (!next) return false;
    span(from, next.id);
    show(next.id);
    return true;
  };

  // Shift with an arrow in a line picks lines once there is no more of
  // the line that way.
  const fromLine = (id: string, e: KeyboardEvent<HTMLElement>) => {
    const by = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
    if (!by || !e.shiftKey || e.ctrlKey || e.metaKey || e.altKey) return false;
    if (!focusAtEdge(e.currentTarget, by) || !step(id, id, by)) return false;
    e.preventDefault();
    return true;
  };

  // Puts the caret in a line of what was picked, or by it.
  const leave = (at: Block, edge: "start" | "end") => {
    clear();
    const near = field(at.id);
    if (near) placeCaret(near, edge);
    else root.current?.blur();
  };

  const onKey = (e: KeyboardEvent<HTMLElement>) => {
    if (!pick || !lines.length || e.target !== root.current) return;
    const by = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
    const mod = e.ctrlKey || e.metaKey;
    if (e.key === "Escape") {
      leave(seen.find((b) => b.id === pick.to) ?? lines.at(-1)!, "end");
    } else if (by && e.altKey && !mod) {
      const near = seen[seen.indexOf(by < 0 ? lines[0] : lines.at(-1)!) + by];
      const moved = near && moveLines(blocks, ids, near.id, by > 0);
      if (moved) change(moved);
    } else if (by && !mod && e.shiftKey) {
      step(pick.from, pick.to, by);
    } else if (by && !mod) {
      if (by < 0) leave(lines[0], "start");
      else leave(lines.at(-1)!, "end");
    } else if ((e.key === "Backspace" || e.key === "Delete") && !mod) {
      clear();
      remove(ids);
    } else return;
    e.preventDefault();
    e.stopPropagation();
  };

  const copy = (e: ClipboardEvent) => {
    if (!lines.length || document.activeElement !== root.current) return;
    e.preventDefault();
    // WebKit asks first whether there is anything to copy.
    if (e.type.startsWith("before")) return;
    e.clipboardData?.setData("text/plain", asText(lines, titleOf));
    e.clipboardData?.setData(LINES, toMarkdown(lines, titleOf));
    if (e.type !== "cut") return;
    clear();
    remove(ids);
  };

  // The line under a point, or the nearest one to it.
  const rowAt = (target: EventTarget | null, x: number, y: number) => {
    const own = rowOf(target);
    if (own && root.current?.contains(own)) return own.dataset.block;
    let best: { id?: string; far: number } = { far: Infinity };
    for (const row of root.current?.querySelectorAll<HTMLElement>(
      "[data-block]",
    ) ?? []) {
      const box = row.getBoundingClientRect();
      const far = Math.hypot(
        Math.max(box.left - x, 0, x - box.right),
        Math.max(box.top - y, 0, y - box.bottom),
      );
      if (far < best.far) best = { id: row.dataset.block, far };
    }
    return best.id;
  };

  // A press held in a line's words, and whether it has left the line.
  const held = useRef<{
    id: string;
    words?: { node: Node; offset: number };
    left?: true;
    last?: { x: number; y: number };
  } | null>(null);
  const [pulling, setPulling] = useState(false);
  const letGo = () => {
    held.current = null;
    setPulling(false);
  };
  // WebKit gives the line under the pointer the keys for as long as the
  // button is held.
  const release = () => {
    if (ids.length && held.current?.left) holdKeys();
    letGo();
  };

  const press = (e: MouseEvent) => {
    held.current = null;
    if (e.button !== 0) return;
    const target = e.target instanceof Element ? e.target : null;
    const row = rowOf(target);
    const own = !!row && !!root.current?.contains(row);
    const id = own ? row.dataset.block! : undefined;
    // The handle of a picked line takes them all along.
    if (id && ids.includes(id) && target?.closest("[draggable=true]")) return;
    if (pick) clear();
    if (readOnly || !id || e.shiftKey || e.detail > 1) return;
    if (!target?.closest(BEGINS) || target.closest(ITS_OWN)) return;
    held.current = { id };
  };
  const pull = (target: EventTarget | null, x: number, y: number) => {
    const from = held.current;
    if (!from) return;
    from.last = { x, y };
    const to = rowAt(target, x, y);
    if (!to) return;
    if (to !== from.id) {
      if (!from.left) {
        // Where the words began, for a pointer that comes back.
        const at = getSelection();
        if (at?.anchorNode && field(from.id)?.contains(at.anchorNode))
          from.words = { node: at.anchorNode, offset: at.anchorOffset };
        from.left = true;
        setPulling(true);
      }
      span(from.id, to);
      return;
    }
    if (!from.left) return;
    // Back in its line, the words of it are selected again.
    clear();
    const line = field(from.id);
    const end = line && caretPointAt(x, y);
    if (!end || !from.words || !line.contains(end.node)) return;
    line.focus({ preventScroll: true });
    getSelection()?.setBaseAndExtent(
      from.words.node,
      from.words.offset,
      end.node,
      end.offset,
    );
  };

  // Which way a pointer held at an edge goes on.
  const goOn = () => {
    const from = held.current;
    if (!from?.left || !from.last || !pick) return;
    const box = scrollerOf(root.current).getBoundingClientRect();
    const top = Math.max(box.top, 0);
    const bottom = Math.min(box.bottom, innerHeight);
    if (from.last.y < top + EDGE_PX) step(from.id, pick.to, -1);
    else if (from.last.y > bottom - EDGE_PX) step(from.id, pick.to, 1);
  };

  const latest = useRef({ press, pull, release, copy, goOn });
  useLayoutEffect(() => {
    latest.current = { press, pull, release, copy, goOn };
  });
  useEffect(() => {
    const onDown = (e: MouseEvent) => latest.current.press(e);
    const onMove = (e: MouseEvent) => {
      if (!held.current) return;
      if (!(e.buttons & 1)) return letGo();
      latest.current.pull(e.target, e.clientX, e.clientY);
      // WebKit would select on in the line.
      if (held.current.left) e.preventDefault();
    };
    const onUp = () => latest.current.release();
    const onCopy = (e: Event) => latest.current.copy(e as ClipboardEvent);
    const copies = ["copy", "cut", "beforecopy", "beforecut"];
    document.addEventListener("mousedown", onDown, true);
    document.addEventListener("mousemove", onMove);
    document.addEventListener("mouseup", onUp, true);
    // Words taken up are a drag of their own.
    document.addEventListener("dragstart", letGo, true);
    for (const type of copies) document.addEventListener(type, onCopy);
    return () => {
      document.removeEventListener("mousedown", onDown, true);
      document.removeEventListener("mousemove", onMove);
      document.removeEventListener("mouseup", onUp, true);
      document.removeEventListener("dragstart", letGo, true);
      for (const type of copies) document.removeEventListener(type, onCopy);
    };
  }, []);
  useEffect(() => {
    if (!pulling) return;
    const timer = setInterval(() => latest.current.goOn(), ON_MS);
    return () => clearInterval(timer);
  }, [pulling]);

  return {
    ids,
    pulling,
    clear,
    fromLine,
    onKey,
    // A drag of the lines, or a menu, had the focus.
    hold: () => {
      if (ids.length) root.current?.focus({ preventScroll: true });
    },
  };
}
