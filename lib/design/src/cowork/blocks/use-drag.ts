// What a drag does to a page. The page makes every change itself and
// the browser makes none: left to itself a browser writes a dragged
// line's words where they are let go, and takes dragged words out of
// their line as a second edit, which is saved over the first or lost.
import {
  type DragEvent as ReactDrag,
  type RefObject,
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { caretPointAt, offsetIn, placeCaret } from "../editor/caret";
import { beside, settle } from "../editor/columns";
import { pageBack } from "../editor/undo";
import { sameLines } from "../page/rebase";
import type { Block, Page } from "../port/model";
import { cutWords, dropText, moveLines, moveWords, type Spot } from "./move";
import type { Span, Words } from "./move";

// What a dragged line and dragged words of this page carry. A dragged
// line carries no text, so nothing can write it anywhere as words.
export const LINE_DRAG = "application/x-garam-line";
const WORDS_DRAG = "application/x-garam-words";

// The title above a page's lines, where words are dragged to and from
// it: its element, and the one write of a title and the lines. The page
// that draws both says it to the lines.
export const TitleContext = createContext<
  | {
      ref: RefObject<HTMLElement | null>;
      write: (words: Words) => void;
    }
  | undefined
>(undefined);

interface Held extends Span {
  // The line as it was taken up.
  html: string;
}

interface Change {
  page: string;
  before: Words;
  after: Words;
}

// Whether the page still says what the change left there, as far as
// this person wrote: what another person wrote since does not count.
function stands(now: Words, { before, after }: Change, viewer: string) {
  const was = new Map(before.blocks.map((b) => [b.id, b]));
  const is = new Map(after.blocks.map((b) => [b.id, b]));
  const held = new Map(now.blocks.map((b) => [b.id, b]));
  const same = (a?: Block, b?: Block) =>
    a && b ? sameLines([a], [b]) : a === b;
  const order = (blocks: Block[]) =>
    blocks
      .filter((b) => held.has(b.id) && is.has(b.id))
      .map((b) => b.id)
      .join();
  return (
    now.title === after.title &&
    [...new Set([...was.keys(), ...is.keys()])].every(
      (id) => same(was.get(id), is.get(id)) || same(held.get(id), is.get(id)),
    ) &&
    now.blocks.every((b) => b.by !== viewer || same(b, is.get(b.id))) &&
    order(now.blocks) === order(after.blocks)
  );
}

const elementOf = (node: EventTarget | Node | null) =>
  node instanceof Element
    ? node
    : node instanceof Node
      ? node.parentElement
      : null;

// The character of a line that a point of the screen falls before.
function offsetAt(line: HTMLElement, x: number, y: number) {
  const at = caretPointAt(x, y);
  if (at && line.contains(at.node)) return offsetIn(line, at.node, at.offset);
  const box = line.getBoundingClientRect();
  return y < box.top || (y <= box.bottom && x < box.left)
    ? 0
    : (line.textContent ?? "").length;
}

type Side = "left" | "right";

// The side of a row a point is at, near enough to its edge to mean a
// column there.
function sideAt(row: Element, x: number): Side | undefined {
  const box = row.getBoundingClientRect();
  if (!box.width) return undefined;
  const near = Math.min(Math.max(box.width * 0.15, 32), 96);
  if (x < box.left + near) return "left";
  return x > box.right - near ? "right" : undefined;
}

// The drags of a page's lines: what each takes up, what letting go
// writes, and the Ctrl+Z that takes it back.
export function useDrag({
  root,
  page,
  readOnly,
  viewer,
  picked,
  setBlocks,
  focus,
}: {
  root: RefObject<HTMLDivElement | null>;
  page: Page;
  readOnly: boolean;
  viewer: string;
  // The lines picked, which go with any one of them.
  picked: string[];
  setBlocks: (blocks: Block[]) => void;
  focus: (line: string, at: number) => void;
}) {
  const [drag, setDrag] = useState<{
    // The lines on their way.
    ids: string[];
    over?: string;
    after?: boolean;
    // Set where the line would make a column, on that side of the other.
    side?: Side;
  } | null>(null);
  const title = useContext(TitleContext);
  const held = useRef<Held | null>(null);
  const changes = useRef<Change[]>([]);
  const words = (): Words => ({ title: page.title, blocks: page.blocks });

  const write = (next: Words) => {
    if (next.title !== page.title) title!.write(next);
    else setBlocks(next.blocks);
  };
  const change = (made: Words) => {
    const next = { ...made, blocks: settle(page.blocks, made.blocks) };
    changes.current.push({ page: page.id, before: words(), after: next });
    write(next);
  };

  // The line, or the title, that an element is or stands in, where it
  // takes writing.
  const fieldOf = (node: EventTarget | Node | null) => {
    const field = elementOf(node)?.closest<HTMLElement>(
      '[role="textbox"][contenteditable="true"]',
    );
    // A table's cell is no line: its words are not dragged as one's.
    if (!field || field.closest("table")) return null;
    if (field === title?.ref.current) return { field, line: null };
    const id = field.closest<HTMLElement>("[data-block]")?.dataset.block;
    return id && root.current?.contains(field) ? { field, line: id } : null;
  };

  const take = (e: DragEvent) => {
    held.current = null;
    const target = elementOf(e.target);
    if (readOnly || !target || !e.dataTransfer) return;
    const selection = getSelection();
    let found: { field: HTMLElement; line: string | null } | null = null;
    let start = 0;
    let end = 0;
    if (
      selection?.rangeCount &&
      !selection.isCollapsed &&
      selection.getRangeAt(0).intersectsNode(e.target as Node)
    ) {
      const range = selection.getRangeAt(0);
      found = fieldOf(range.startContainer);
      if (!found?.field.contains(range.endContainer)) return;
      start = offsetIn(found.field, range.startContainer, range.startOffset);
      end = offsetIn(found.field, range.endContainer, range.endOffset);
    } else {
      // A link or a name dragged by itself, with nothing selected.
      const mark = target.closest("a, [data-chip]");
      found = fieldOf(mark);
      if (!mark || !found) return;
      start = offsetIn(found.field, mark, 0);
      end = start + (mark.textContent ?? "").length;
    }
    if (!found) return;
    const html =
      found.line === null
        ? page.title
        : page.blocks.find((b) => b.id === found.line)?.text;
    if (html === undefined) return;
    held.current = { line: found.line, start, end, html };
    e.dataTransfer.setData(WORDS_DRAG, "");
    if (found.line !== null)
      e.dataTransfer.setData("text/html", cutWords(html, start, end).taken);
  };

  // Where words let go here would be written.
  const spotOf = (e: DragEvent): Spot | null => {
    let found = fieldOf(e.target);
    if (!found) {
      // Beside a line's words, as at its bullet or its box.
      const row = elementOf(e.target)?.closest<HTMLElement>("[data-block]");
      found = fieldOf(row?.querySelector('[role="textbox"]') ?? null);
    }
    if (!found) return null;
    return {
      line: found.line,
      at: offsetAt(found.field, e.clientX, e.clientY),
    };
  };

  const carried = (e: DragEvent) => {
    const types = [...(e.dataTransfer?.types ?? [])];
    if (types.includes("Files") || types.includes(LINE_DRAG)) return null;
    if (types.includes(WORDS_DRAG) && held.current) return "words";
    return types.includes("text/plain") ? "text" : null;
  };
  // A held key is told as itself, or only as a drag that may but copy.
  const copies = (e: DragEvent) =>
    e.ctrlKey || e.altKey || e.dataTransfer?.effectAllowed === "copy";

  const over = (e: DragEvent) => {
    const what = readOnly ? null : carried(e);
    if (!what) return;
    const spot = spotOf(e);
    // Words of the page let go outside its words stay where they are.
    if (!spot && what === "text") return;
    e.preventDefault();
    e.dataTransfer!.dropEffect = !spot
      ? "none"
      : what === "words" && !copies(e)
        ? "move"
        : "copy";
  };

  const drop = (e: DragEvent) => {
    const what = readOnly || e.defaultPrevented ? null : carried(e);
    const from = held.current;
    held.current = null;
    const spot = what && spotOf(e);
    if (!spot) return;
    e.preventDefault();
    // Said to be a copy, so that the browser takes nothing out of the
    // line the words came from: that is done here.
    e.dataTransfer!.dropEffect = "copy";
    const now = words();
    let made: ReturnType<typeof moveWords>;
    if (what === "words" && from) {
      const source =
        from.line === null
          ? now.title
          : now.blocks.find((b) => b.id === from.line)?.text;
      // The line was written while its words were on their way.
      if (source !== from.html) return;
      made = moveWords(now, from, spot, copies(e), viewer);
    } else {
      const text = e.dataTransfer!.getData("text/plain");
      made = dropText(now, spot, text, viewer);
    }
    if (!made) return;
    change(made.words);
    if (spot.line !== null) focus(spot.line, made.end);
    else placeCaret(title!.ref.current!, "end");
  };

  const undo = (e: KeyboardEvent) => {
    if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return;
    if (e.code !== "KeyZ" || e.isComposing || readOnly) return;
    const at = elementOf(e.target);
    const area = root.current?.closest("[data-page-area]") ?? root.current;
    if (at !== document.body && !area?.contains(at)) return;
    const last = changes.current.at(-1);
    if (last?.page !== page.id || !stands(words(), last, viewer)) return;
    e.preventDefault();
    changes.current.pop();
    const back = pageBack(
      page,
      { ...page, ...last.before },
      { ...page, ...last.after },
    );
    write({ title: back.title, blocks: back.blocks });
  };

  const latest = useRef({ take, over, drop, undo });
  useLayoutEffect(() => {
    latest.current = { take, over, drop, undo };
  });
  useEffect(() => {
    const own = root.current;
    const area = own?.closest<HTMLElement>("[data-page-area]") ?? own;
    if (!area) return;
    const onStart = (e: Event) => latest.current.take(e as DragEvent);
    const onOver = (e: Event) => latest.current.over(e as DragEvent);
    const onDrop = (e: Event) => latest.current.drop(e as DragEvent);
    const onEnd = () => (held.current = null);
    const onKey = (e: KeyboardEvent) => latest.current.undo(e);
    area.addEventListener("dragstart", onStart);
    area.addEventListener("dragenter", onOver);
    area.addEventListener("dragover", onOver);
    area.addEventListener("drop", onDrop);
    area.addEventListener("dragend", onEnd);
    addEventListener("keydown", onKey, true);
    return () => {
      area.removeEventListener("dragstart", onStart);
      area.removeEventListener("dragenter", onOver);
      area.removeEventListener("dragover", onOver);
      area.removeEventListener("drop", onDrop);
      area.removeEventListener("dragend", onEnd);
      removeEventListener("keydown", onKey, true);
    };
  }, [root]);

  // Several lines make no column.
  const besideOf = (near: string, side: Side) =>
    drag?.ids.length === 1
      ? beside(page.blocks, drag.ids[0], near, side, viewer)
      : null;

  // Where a line let go on a row would go: to a side of it where a
  // column can be made there, else above or below.
  const landing = (e: ReactDrag, b: Block) => {
    const box = e.currentTarget.getBoundingClientRect();
    const side = sideAt(e.currentTarget, e.clientX);
    return {
      after: e.clientY > box.top + box.height / 2,
      side: side && besideOf(b.id, side) ? side : undefined,
    };
  };

  // An engine may not say that a line's drag was given up, so what is
  // over the page is asked for, not what was taken up last.
  const lifted = (e: ReactDrag) =>
    e.dataTransfer.types.includes(LINE_DRAG) ? drag : null;

  const dropLine = (near: string, after: boolean, side?: Side) => {
    const blocks = side
      ? besideOf(near, side)
      : moveLines(page.blocks, drag!.ids, near, after);
    if (blocks) change({ title: page.title, blocks });
  };

  // The handle takes a line up, and a row says where it would land.
  return {
    line: drag,
    change: (blocks: Block[]) => change({ title: page.title, blocks }),
    start: (id: string, e: ReactDrag) => {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData(LINE_DRAG, id);
      setDrag({ ids: picked.includes(id) ? picked : [id] });
    },
    over: (e: ReactDrag, b: Block) => {
      const drag = lifted(e);
      if (!drag) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const { after, side } = landing(e, b);
      const to = drag.ids.includes(b.id) ? undefined : b.id;
      if (drag.over !== to || drag.after !== after || drag.side !== side)
        setDrag({ ...drag, over: to, after, side });
    },
    drop: (e: ReactDrag, b: Block) => {
      if (!lifted(e)) return;
      e.preventDefault();
      const { after, side } = landing(e, b);
      setDrag(null);
      dropLine(b.id, after, side);
    },
    // Between two rows a line lands where the mark shows it would.
    overGap: (e: ReactDrag) => {
      if (!lifted(e)?.over || e.defaultPrevented) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
    },
    dropGap: (e: ReactDrag) => {
      const drag = lifted(e);
      if (!drag?.over || e.defaultPrevented) return;
      e.preventDefault();
      setDrag(null);
      dropLine(drag.over, !!drag.after, drag.side);
    },
    end: () => setDrag(null),
  };
}
