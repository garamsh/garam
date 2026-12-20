import { cn } from "@garam/design/lib/utils";
import { FileTextIcon, GripVerticalIcon, PlusIcon } from "lucide-react";
import {
  type DragEvent,
  type KeyboardEvent,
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
  placeCaret,
  rangeOf,
  splitAtCaret,
  textLength,
} from "./caret";
import { reveal } from "./design";
import { Editable } from "./Editable";
import { useT } from "./i18n";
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
  const refs = useRef(new Map<string, HTMLDivElement | null>());
  const focusNext = useRef<{ id: string; at: number | "start" | "end" } | null>(
    null,
  );
  const [slash, setSlash] = useState<Slash | null>(null);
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

  const insertAfter = (index: number, made: Block, then = true) => {
    const next = [...blocks];
    next.splice(index + 1, 0, made);
    set(next);
    if (then) focus(made.id, "start");
    return made;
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
        if (choice.type === "divider") {
          const line = block("p");
          const next = [...base];
          next.splice(
            emptyLine ? index : index + 1,
            emptyLine ? 1 : 0,
            block("divider"),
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
    if (!drag?.over) return setDrag(null);
    const moving = blocks.find((x) => x.id === drag.id)!;
    const rest = blocks.filter((x) => x.id !== drag.id);
    const at = rest.findIndex((x) => x.id === drag.over) + (drag.after ? 1 : 0);
    rest.splice(at, 0, moving);
    set(rest);
    setDrag(null);
  };

  let number = 0;
  return (
    <div className="flex flex-col gap-0.5" onDragEnd={() => setDrag(null)}>
      {blocks.map((b, index) => {
        number = b.type === "number" ? number + 1 : 0;
        const line = (
          <BlockLine
            b={b}
            number={number}
            readOnly={readOnly}
            setRef={(el) => refs.current.set(b.id, el)}
            onInput={(html) => onInput(b, html)}
            onKey={(e) => onKey(b, index, e)}
            onPasteLines={(lines) => pasteLines(index, lines)}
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
            onDragOver={(e) => dragOver(e, b)}
            onDrop={drop}
            className={cn(
              "group/row relative -mx-1 rounded px-1",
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
                first={index === 0}
                last={index === blocks.length - 1}
                move={(by) => move(b.id, by)}
                turn={(type) => {
                  replace(b.id, { type });
                  focus(b.id, "end");
                }}
                remove={() =>
                  set(
                    blocks.length > 1
                      ? blocks.filter((x) => x.id !== b.id)
                      : [block("p")],
                  )
                }
                onAdd={() => {
                  const made = insertAfter(index, block("p"));
                  requestAnimationFrame(() => {
                    const el = refs.current.get(made.id);
                    if (!el) return;
                    document.execCommand("insertText", false, "/");
                  });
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
            {b.writing && <WritingMark who={b.writing} />}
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
  first,
  last,
  move,
  turn,
  remove,
  onAdd,
  onDragStart,
  top,
}: {
  b: Block;
  first: boolean;
  last: boolean;
  move: (by: -1 | 1) => void;
  turn: (type: BlockType) => void;
  remove: () => void;
  onAdd: () => void;
  onDragStart: (e: DragEvent) => void;
  top: string;
}) {
  const { t } = useT();
  const app = useApp();
  const target =
    "flex size-6 items-center justify-center rounded hover:bg-muted hover:text-foreground [@media(pointer:coarse)]:size-11";
  return (
    <div
      className={cn(
        "absolute top-1 -left-13 flex items-center text-muted-foreground [@media(pointer:coarse)]:-left-23",
        reveal(app.design, "row"),
        top,
      )}
      contentEditable={false}
    >
      <button
        type="button"
        aria-label={t("addBelow")}
        title={t("addBelow")}
        onClick={onAdd}
        className={target}
      >
        <PlusIcon className="size-4" />
      </button>
      <DropdownMenu>
        <DropdownMenuTrigger
          draggable
          aria-label={t("lineMenu")}
          title={t("dragToMove")}
          onDragStart={onDragStart}
          className={cn(target, "cursor-grab active:cursor-grabbing")}
        >
          <GripVerticalIcon className="size-4" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-auto min-w-48">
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
                  </DropdownMenuItem>
                ))}
              </DropdownMenuSubContent>
            </DropdownMenuSub>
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
    <span className="pointer-events-none absolute top-1.5 -right-20 w-16 truncate text-xs text-muted-foreground/0 transition-colors duration-150 group-hover/row:text-muted-foreground/55">
      {name(by)}
    </span>
  );
}

// A bot writing a line shows like a cursor of its own: its colour at
// the line's edge and its name, never a lock.
function WritingMark({ who }: { who: string }) {
  const name = useName();
  return (
    <span className="pointer-events-none absolute top-0 -left-2 flex h-full items-start">
      <span className="h-full w-0.5 animate-pulse rounded bg-violet-500/70" />
      <span className="ml-1 -translate-y-3 rounded bg-violet-500/80 px-1 text-[0.6875rem] leading-4 text-white">
        {name(who)}
      </span>
    </span>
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
  const text = (
    <Editable
      ref={setRef}
      readOnly={readOnly}
      html={b.text}
      onChange={onInput}
      onKeyDown={onKey}
      onPasteLines={onPasteLines}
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
          <input
            type="checkbox"
            checked={!!b.checked}
            onChange={toggle}
            disabled={readOnly}
            aria-label={plain(b.text) || t("block.todo")}
            className="mt-[0.4375rem] size-4 shrink-0 accent-primary"
          />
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
