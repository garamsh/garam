import { cn } from "@garam/design/lib/utils";
import { FileTextIcon, GripVerticalIcon } from "lucide-react";
import {
  type DragEvent,
  type KeyboardEvent,
  type MouseEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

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
} from "@garam/design/ui/dropdown-menu";

import { BotBlock } from "./BotBlock";
import {
  caretOffset,
  caretRect,
  collapsed,
  escapeHtml,
  placeCaret,
  rangeOf,
  safeHref,
  splitAtCaret,
  textLength,
} from "./caret";
import { reveal } from "./design";
import { typing, useTyping } from "./typing";
import { Editable } from "./Editable";
import { Canvas, FileLine, fileBlock } from "./Media";
import { useT } from "./i18n";
import { MARKDOWN_KEY } from "./keys";
import {
  type Block,
  type BlockType,
  block,
  ME,
  type Page,
  plain,
} from "./model";
import { person, useName } from "./People";
import { SlashMenu, type SlashChoice } from "./SlashMenu";
import { useApp } from "./app-context";
import { useStore } from "./store";

const CONTINUES: BlockType[] = ["bullet", "number", "todo"];
const TEXTUAL: BlockType[] = [
  "p",
  "h1",
  "h2",
  "h3",
  "bullet",
  "number",
  "todo",
  "quote",
];

// The markdown a line may start with, and the block it turns into.
const SHORTCUTS: [RegExp, BlockType][] = [
  [/^###\s/, "h3"],
  [/^##\s/, "h2"],
  [/^#\s/, "h1"],
  [/^[-*]\s/, "bullet"],
  [/^1[.)]\s/, "number"],
  [/^\[\s?\]\s/, "todo"],
  [/^>\s/, "quote"],
];

const STYLE: Partial<Record<BlockType, string>> = {
  p: "text-page",
  h1: "mt-6 text-heading-1 leading-snug font-[550] tracking-tight",
  h2: "mt-4 text-heading-2 leading-snug font-[550]",
  h3: "mt-3 text-page leading-snug font-semibold",
  bullet: "text-page",
  number: "text-page",
  todo: "text-page",
  quote: "text-page",
};

interface Slash {
  blockId: string;
  // Where the slash is in the line's text.
  at: number;
  query: string;
  rect: DOMRect;
  chosen: number;
}

// The body of a page: lines written in place. Enter starts a line,
// Backspace at a line's start joins it to the one above, / opens the
// commands, and a line is dragged by the handle its hover shows.
export function Blocks({ page, readOnly }: { page: Page; readOnly: boolean }) {
  const { t } = useT();
  const { act } = useStore();
  const app = useApp();
  const ty = useTyping();
  const refs = useRef(new Map<string, HTMLDivElement | null>());
  const focusNext = useRef<{ id: string; at: number | "start" | "end" } | null>(
    null,
  );
  const [slash, setSlash] = useState<Slash | null>(null);
  // The line whose menu is open from the keyboard (Ctrl+/).
  const [menuFor, setMenuFor] = useState<string | null>(null);
  const [drag, setDrag] = useState<{
    id: string;
    over?: string;
    after?: boolean;
  } | null>(null);

  const blocks = page.blocks;
  const set = (next: Block[]) => act.setBlocks(page.id, next);

  useLayoutEffect(() => {
    const want = focusNext.current;
    if (!want) return;
    const el = refs.current.get(want.id);
    if (el) {
      placeCaret(el, want.at);
      focusNext.current = null;
    }
  });

  const focus = (id: string, at: number | "start" | "end") => {
    focusNext.current = { id, at };
  };

  const replace = (id: string, patch: Partial<Block>) =>
    set(blocks.map((b) => (b.id === id ? { ...b, ...patch, by: ME } : b)));

  const onInput = (b: Block, html: string) => {
    if (b.type === "p") {
      const text = plain(html);
      if (text === "---") {
        const index = blocks.indexOf(b);
        const next = [...blocks];
        const after = block("p");
        next.splice(
          index,
          1,
          { ...b, type: "divider", text: "", by: ME },
          after,
        );
        set(next);
        focus(after.id, "start");
        return;
      }
      for (const [pattern, type] of SHORTCUTS) {
        if (pattern.test(text)) {
          const stripped = html.replace(
            /^(#{1,3}|[-*]|1[.)]|\[\s?\]|>)(\s|&nbsp;)/,
            "",
          );
          replace(b.id, { type, text: stripped });
          focus(b.id, "start");
          return;
        }
      }
    }
    replace(b.id, { text: html });
    const el = refs.current.get(b.id);
    if (!el) return;
    const caret = caretOffset(el);
    const line = el.textContent ?? "";
    if (slash && slash.blockId === b.id) {
      if (caret <= slash.at || line[slash.at] !== "/") setSlash(null);
      else
        setSlash({
          ...slash,
          query: line.slice(slash.at + 1, caret),
          chosen: 0,
        });
      return;
    }
    if (
      line[caret - 1] === "/" &&
      (caret === 1 || /\s/.test(line[caret - 2]))
    ) {
      const rect = caretRect();
      if (rect)
        setSlash({ blockId: b.id, at: caret - 1, query: "", rect, chosen: 0 });
    }
  };

  // Takes the typed "/command" out of its line before the command runs.
  const dropSlashText = (s: Slash): Block | undefined => {
    const el = refs.current.get(s.blockId);
    const b = blocks.find((x) => x.id === s.blockId);
    if (!el || !b) return undefined;
    rangeOf(el, s.at, s.at + 1 + s.query.length).deleteContents();
    const html = el.innerHTML === "<br>" ? "" : el.innerHTML;
    return { ...b, text: html };
  };

  const runSlash = (choice: SlashChoice) => {
    const s = slash;
    setSlash(null);
    if (!s) return;
    const b = dropSlashText(s);
    if (!b) return;
    const index = blocks.findIndex((x) => x.id === b.id);
    const emptyLine = plain(b.text).trim() === "";
    const base = blocks.map((x) => (x.id === b.id ? b : x));
    const put = (made: Block) => {
      const next = [...base];
      if (emptyLine) next.splice(index, 1, { ...made, id: b.id });
      else next.splice(index + 1, 0, made);
      set(next);
      return emptyLine ? b.id : made.id;
    };
    switch (choice.kind) {
      case "block": {
        if (choice.type === "divider" || choice.type === "canvas") {
          // A line that holds no text is followed by one that does, so
          // writing goes on below it.
          const line = block("p");
          const next = [...base];
          next.splice(
            emptyLine ? index : index + 1,
            emptyLine ? 1 : 0,
            block(
              choice.type,
              "",
              ME,
              choice.type === "canvas" ? { strokes: [] } : {},
            ),
            line,
          );
          set(next);
          focus(line.id, "start");
          return;
        }
        const id = put(block(choice.type, emptyLine ? "" : "", ME));
        focus(id, "start");
        return;
      }
      case "view": {
        set(
          emptyLine && base.length > 1
            ? base.filter((x) => x.id !== b.id)
            : base,
        );
        act.setView(page.id, choice.view);
        return;
      }
      case "link": {
        // The line keeps its place while Ctrl+K picks the page.
        set(base);
        app.pickPage((picked) => {
          const ref =
            typeof picked === "string"
              ? picked
              : act.createPage(page.id, { title: picked.title });
          act.insertBlock(
            page.id,
            b.id,
            block("page", "", ME, { ref }),
            emptyLine,
          );
        });
        return;
      }
      case "subpage": {
        const id = act.createPage(page.id, { title: choice.title ?? "" });
        put(block("page", "", ME, { ref: id }));
        app.go(id);
        return;
      }
      case "bot": {
        put(
          block("bot", "", ME, {
            bot: { who: choice.bot, ask: "", state: "asking" },
          }),
        );
        return;
      }
    }
  };

  const onKey = (b: Block, index: number, e: KeyboardEvent<HTMLDivElement>) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    const el = e.currentTarget;
    if (slash && slash.blockId === b.id) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        setSlash({
          ...slash,
          chosen: slash.chosen + (e.key === "ArrowDown" ? 1 : -1),
        });
        return;
      }
      if (e.key === "Enter") {
        e.preventDefault();
        document.dispatchEvent(new CustomEvent("slash-choose"));
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setSlash(null);
        return;
      }
    }
    // The line's handle and checkbox are out of the Tab order: one Tab
    // stop a line. Ctrl+/ opens the handle's menu and Ctrl+Enter ticks
    // a to-do, from the line itself.
    if ((e.ctrlKey || e.metaKey) && (e.key === "/" || e.code === "Slash")) {
      e.preventDefault();
      setMenuFor(b.id);
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && b.type === "todo") {
      e.preventDefault();
      replace(b.id, { checked: !b.checked });
      return;
    }
    if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      e.preventDefault();
      const at = caretOffset(el);
      move(b.id, e.key === "ArrowUp" ? -1 : 1);
      focus(b.id, at);
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      if (b.text === "" && b.type !== "p") {
        replace(b.id, { type: "p" });
        focus(b.id, "start");
        return;
      }
      const [before, after] = splitAtCaret(el);
      const made = block(CONTINUES.includes(b.type) ? b.type : "p", after);
      const next = [...blocks];
      next.splice(index, 1, { ...b, text: before, by: ME }, made);
      set(next);
      focus(made.id, "start");
      return;
    }
    if (e.key === "Backspace" && collapsed() && caretOffset(el) === 0) {
      if (b.type !== "p") {
        e.preventDefault();
        replace(b.id, { type: "p" });
        focus(b.id, "start");
        return;
      }
      if (index === 0) return;
      e.preventDefault();
      const prev = blocks[index - 1];
      if (!TEXTUAL.includes(prev.type)) {
        set(blocks.filter((x) => x.id !== prev.id));
        focus(b.id, "start");
        return;
      }
      const join = plain(prev.text).length;
      const next = blocks
        .filter((x) => x.id !== b.id)
        .map((x) =>
          x.id === prev.id ? { ...x, text: x.text + b.text, by: ME } : x,
        );
      set(next);
      focus(prev.id, join);
      return;
    }
    if (e.key === "ArrowUp" && collapsed() && caretOffset(el) === 0) {
      const prev = blocks
        .slice(0, index)
        .reverse()
        .find((x) => TEXTUAL.includes(x.type));
      if (prev) {
        e.preventDefault();
        placeCaret(refs.current.get(prev.id)!, "end");
      } else if (index === 0) {
        e.preventDefault();
        app.focusTitle();
      }
      return;
    }
    if (
      e.key === "ArrowDown" &&
      collapsed() &&
      caretOffset(el) === textLength(el)
    ) {
      const next = blocks
        .slice(index + 1)
        .find((x) => TEXTUAL.includes(x.type));
      if (next) {
        e.preventDefault();
        placeCaret(refs.current.get(next.id)!, "start");
      }
    }
  };

  // Moves a line one place up or down: the keyboard's way to do what a
  // drag does (Alt+↑, Alt+↓, or the handle's menu).
  const move = (id: string, by: -1 | 1) => {
    const at = blocks.findIndex((x) => x.id === id);
    const to = at + by;
    if (at < 0 || to < 0 || to >= blocks.length) return;
    const next = [...blocks];
    [next[at], next[to]] = [next[to], next[at]];
    set(next);
  };

  const pasteLines = (index: number, lines: string[]) => {
    const made = lines.map((l) =>
      block("p", l.replace(/&/g, "&amp;").replace(/</g, "&lt;")),
    );
    const next = [...blocks];
    next.splice(index + 1, 0, ...made);
    set(next);
    if (made.length) focus(made[made.length - 1].id, "end");
  };

  // A drop puts the dragged line above or below the line it is over.
  const dragOver = (e: DragEvent, b: Block) => {
    if (!drag || drag.id === b.id) return;
    e.preventDefault();
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const after = e.clientY > box.top + box.height / 2;
    if (drag.over !== b.id || drag.after !== after)
      setDrag({ ...drag, over: b.id, after });
  };
  const drop = () => {
    if (!drag) return;
    if (!drag.over) return setDrag(null);
    const moving = blocks.find((x) => x.id === drag.id)!;
    const rest = blocks.filter((x) => x.id !== drag.id);
    const at = rest.findIndex((x) => x.id === drag.over) + (drag.after ? 1 : 0);
    rest.splice(at, 0, moving);
    set(rest);
    setDrag(null);
  };

  // Files dropped or pasted become file lines after the line they land
  // on, or at the end.
  const addFiles = async (files: File[], after?: string) => {
    if (readOnly || !files.length) return;
    const made = await Promise.all(files.map(fileBlock));
    const next = [...page.blocks];
    const at = after ? next.findIndex((x) => x.id === after) + 1 : next.length;
    next.splice(at || next.length, 0, ...made);
    set(next);
  };
  const filesOver = (e: DragEvent) => {
    if (readOnly || !e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
  };
  const dropFiles = (e: DragEvent) => {
    if (readOnly || !e.dataTransfer.files.length) return;
    e.preventDefault();
    const row = (e.target as HTMLElement).closest<HTMLElement>("[data-block]");
    void addFiles([...e.dataTransfer.files], row?.dataset.block);
  };

  let number = 0;
  // A bot's cursor names the line it is on as a reader counts them: the
  // bot's own line, which holds no words of the page, is not one.
  let lineNo = 0;
  return (
    <div
      className="flex flex-col gap-0.5"
      onDragEnd={() => setDrag(null)}
      onDragOver={filesOver}
      onDrop={dropFiles}
    >
      {blocks.map((b, index) => {
        number = b.type === "number" ? number + 1 : 0;
        if (b.type !== "bot") lineNo += 1;
        const cell = ty.cells[b.id];
        const line = (
          <BlockLine
            b={
              cell && b.rows
                ? {
                    ...b,
                    // Rows above the cursor's are whole; in its row the
                    // cells before it are whole and those after empty.
                    rows: b.rows
                      .slice(0, cell.row + 1)
                      .map((r, i) =>
                        i < cell.row
                          ? r
                          : r.map((c, j) =>
                              j < cell.col
                                ? c
                                : j === cell.col
                                  ? c.slice(0, cell.chars)
                                  : "",
                            ),
                      ),
                  }
                : ty.shown[b.id] === undefined
                  ? b
                  : {
                      ...b,
                      text: escapeHtml(plain(b.text).slice(0, ty.shown[b.id])),
                    }
            }
            number={number}
            readOnly={readOnly || ty.shown[b.id] !== undefined}
            setRef={(el) => refs.current.set(b.id, el)}
            onInput={(html) => {
              typing.release(b.id);
              onInput(b, html);
            }}
            onKey={(e) => onKey(b, index, e)}
            onPasteLines={(lines) => pasteLines(index, lines)}
            onPasteFiles={(files) => void addFiles(files, b.id)}
            patch={(change) => replace(b.id, change)}
            toggle={() => replace(b.id, { checked: !b.checked })}
            placeholder={
              blocks.length === 1 && index === 0
                ? t("emptyLine")
                : t("typeSlash")
            }
            alwaysHint={blocks.length === 1 && b.text === "" && b.type === "p"}
          />
        );
        return (
          <div
            key={b.id}
            data-block={b.id}
            onDragOver={(e) => dragOver(e, b)}
            onDrop={drop}
            className={cn(
              "group/row relative -mx-1 rounded px-1 touch:pr-12",
              b.writing && "bot-line-in",
              drag?.id === b.id && "opacity-40",
              drag?.over === b.id &&
                (drag.after
                  ? "shadow-[0_2px_0_0_var(--color-primary)]"
                  : "shadow-[0_-2px_0_0_var(--color-primary)]"),
            )}
          >
            {!readOnly && (
              <RowHandles
                b={b}
                menuOpen={menuFor === b.id}
                setMenuOpen={(on) => setMenuFor(on ? b.id : null)}
                backToLine={() => {
                  const el = refs.current.get(b.id);
                  if (el && document.contains(el)) placeCaret(el, "end");
                }}
                first={index === 0}
                last={index === blocks.length - 1}
                move={(by) => move(b.id, by)}
                turn={(type, tick) => {
                  replace(b.id, tick ? { checked: !b.checked } : { type });
                  focus(b.id, "end");
                }}
                remove={() => {
                  // The caret goes to the end of the line above, or of
                  // the one below where this was the first.
                  const keep = blocks.length > 1 ? blocks : [block("p")];
                  const left = keep.filter((x) => x.id !== b.id);
                  const near = [
                    ...blocks.slice(0, index).reverse(),
                    ...blocks.slice(index + 1),
                  ].find((x) => TEXTUAL.includes(x.type));
                  set(left);
                  if (blocks.length === 1) focus(left[0].id, "end");
                  else if (near) focus(near.id, "end");
                }}
                onDragStart={(e) => {
                  e.dataTransfer.effectAllowed = "move";
                  e.dataTransfer.setData("text/plain", plain(b.text));
                  setDrag({ id: b.id });
                }}
                top={
                  b.type === "h1"
                    ? "mt-7"
                    : b.type === "h2"
                      ? "mt-5"
                      : b.type === "h3"
                        ? "mt-3"
                        : ""
                }
              />
            )}
            {line}
            <AuthorMark by={b.by} />
            {(b.writing || ty.trail[b.id]) && (
              <span
                aria-hidden
                className={cn(
                  "pointer-events-none absolute inset-y-0.5 -left-2 w-[3px] rounded bg-violet-500 transition-opacity duration-[600ms]",
                  !b.writing && "opacity-40",
                  ty.trail[b.id] === "fade" && "opacity-0",
                )}
              />
            )}
            {(ty.cursor === b.id || ty.leaving === b.id) && (
              <CursorTag
                who={b.writing ?? b.by}
                n={lineNo}
                at={refs.current.get(b.id) ?? null}
                typed={
                  cell
                    ? cell.row * 1e6 + cell.col * 1e3 + cell.chars
                    : ty.shown[b.id]
                }
                leaving={ty.leaving === b.id}
                table={b.type === "table"}
              />
            )}
          </div>
        );
      })}
      {slash && (
        <SlashMenu
          query={slash.query}
          rect={slash.rect}
          chosen={slash.chosen}
          page={page}
          choose={runSlash}
          close={() => setSlash(null)}
        />
      )}
    </div>
  );
}

// What a line's hover (or focus, or a touch screen) shows at its left:
// + adds a line with the commands open, and the handle drags the line
// or, clicked, opens what else can be done to it.
function RowHandles({
  b,
  menuOpen,
  setMenuOpen,
  backToLine,
  first,
  last,
  move,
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
  turn: (type: BlockType, tick?: boolean) => void;
  remove: () => void;
  onDragStart: (e: DragEvent) => void;
  top: string;
}) {
  const { t } = useT();
  const app = useApp();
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
        reveal(app.design, "row"),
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
            <DropdownMenuShortcut>Alt ↑</DropdownMenuShortcut>
          </DropdownMenuItem>
          <DropdownMenuItem disabled={last} onSelect={() => move(1)}>
            {t("moveDown")}
            <DropdownMenuShortcut>Alt ↓</DropdownMenuShortcut>
          </DropdownMenuItem>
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
              <DropdownMenuShortcut>Ctrl Enter</DropdownMenuShortcut>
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

// Who wrote a line, shown faintly beside it on hover where it was not
// the person reading.
function AuthorMark({ by }: { by: string }) {
  const name = useName();
  if (by === ME || !person(by)) return null;
  return (
    <span className="pointer-events-none absolute top-1.5 -right-20 w-16 truncate text-xs text-muted-foreground/0 transition-colors duration-150 group-hover/row:text-muted-foreground">
      {name(by)}
    </span>
  );
}

// The bot's cursor, as another person's would be: a line two pixels wide
// and one line of text high at the end of what it has written, and its
// name tag joined to that line's right, both moving with the text. In a
// table they stand in the cell being written. A tag with no room at its
// right goes under the line, and on a touch screen it never covers the
// handle at the line's right.
function CursorTag({
  who,
  n,
  at,
  typed,
  leaving,
  table,
}: {
  who: string;
  n: number;
  at: HTMLDivElement | null;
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
    let host: HTMLElement | null = at;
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
            ? "rounded-[4px_10px_10px_10px]"
            : "rounded-[0_10px_10px_10px]",
          leaving && "bot-tag-out",
        )}
      >
        {t("botCursor", { bot: name(who), n })}
      </span>
    </>
  );
}

function BlockLine({
  b,
  number,
  readOnly,
  setRef,
  onInput,
  onKey,
  onPasteLines,
  onPasteFiles,
  patch,
  toggle,
  placeholder,
  alwaysHint,
}: {
  b: Block;
  number: number;
  readOnly: boolean;
  setRef: (el: HTMLDivElement | null) => void;
  onInput: (html: string) => void;
  onKey: (e: KeyboardEvent<HTMLDivElement>) => void;
  onPasteLines: (lines: string[]) => void;
  onPasteFiles: (files: File[]) => void;
  patch: (change: Partial<Block>) => void;
  toggle: () => void;
  placeholder: string;
  alwaysHint: boolean;
}) {
  const { t } = useT();
  const { state } = useStore();
  const app = useApp();
  if (b.type === "divider") return <hr className="my-3 border-border" />;
  if (b.type === "page") {
    const target = b.ref ? state.pages[b.ref] : undefined;
    return (
      <button
        type="button"
        onClick={(e) => {
          if (!target) return;
          // Ctrl or Cmd keeps this page and opens the link in a tab.
          if (e.ctrlKey || e.metaKey) open(`#/p/${target.id}`, "_blank");
          else app.go(target.id);
        }}
        className="flex w-full items-center gap-2 rounded py-1 text-left text-page underline decoration-border underline-offset-4 hover:bg-muted/60"
      >
        <FileTextIcon className="size-4 text-muted-foreground" />
        {target?.title || t("untitled")}
      </button>
    );
  }
  if (b.type === "bot") return <BotBlock b={b} />;
  if (b.type === "canvas")
    return (
      <Canvas
        strokes={b.strokes ?? []}
        readOnly={readOnly}
        set={(strokes) => patch({ strokes })}
      />
    );
  if (b.type === "file" && b.file) return <FileLine file={b.file} />;
  if (b.type === "table" && b.rows?.length) {
    const [head, ...rows] = b.rows;
    return (
      <div className="my-2 overflow-x-auto rounded-lg border border-border">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="bg-muted/50">
              {head.map((c, i) => (
                <th key={i} className="px-3 py-1.5 font-semibold">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={i} className="border-t border-border">
                {r.map((c, j) => (
                  <td key={j} className="px-3 py-1.5">
                    {c}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }
  // A link in a line opens on a click, and in a tab on Ctrl+click; the
  // words of a link are changed from the keyboard.
  const follow = (e: MouseEvent) => {
    const a = (e.target as HTMLElement).closest("a");
    const href = a?.getAttribute("href");
    if (!href || !safeHref(href)) return;
    e.preventDefault();
    const page = href.match(/^#\/p\/(.+)$/)?.[1];
    if (e.ctrlKey || e.metaKey || !page) open(href, "_blank", "noopener");
    else app.go(page);
  };
  const text = (
    <Editable
      onClick={follow}
      ref={setRef}
      readOnly={readOnly}
      html={b.text}
      onChange={onInput}
      onKeyDown={onKey}
      onPasteLines={onPasteLines}
      onPasteFiles={onPasteFiles}
      placeholder={placeholder}
      label={t(`block.${b.type}` as "block.p")}
      className={cn(
        STYLE[b.type],
        b.type === "todo" && b.checked && "text-muted-foreground line-through",
        alwaysHint &&
          "data-[empty=true]:before:content-[attr(data-placeholder)]",
      )}
    />
  );
  switch (b.type) {
    case "bullet":
      return (
        <div className="flex gap-2">
          <span aria-hidden className="w-5 shrink-0 text-center leading-7">
            •
          </span>
          {text}
        </div>
      );
    case "number":
      return (
        <div className="flex gap-2">
          <span
            aria-hidden
            className="w-5 shrink-0 text-right leading-7 tabular-nums"
          >
            {number}.
          </span>
          {text}
        </div>
      );
    case "todo":
      return (
        <div className="flex gap-2">
          {/* As tall as one line of text (1.7em), so the box sits on
              the first line's middle; on touch, an invisible margin
              around it makes the target 44px without a taller line. */}
          <label className="relative flex h-[1.7rem] w-6 shrink-0 cursor-pointer items-center justify-center self-start touch:after:absolute touch:after:-inset-x-2.5 touch:after:-inset-y-2.5 touch:after:content-['']">
            <input
              type="checkbox"
              tabIndex={-1}
              aria-keyshortcuts="Control+Enter"
              checked={!!b.checked}
              onChange={toggle}
              disabled={readOnly}
              aria-label={plain(b.text) || t("block.todo")}
              className="size-4 accent-primary"
            />
          </label>
          {text}
        </div>
      );
    case "quote":
      return (
        <div className="flex border-l-[3px] border-foreground/70 pl-3">
          {text}
        </div>
      );
    default:
      return <div className="flex">{text}</div>;
  }
}
