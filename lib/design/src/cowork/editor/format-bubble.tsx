import { cn } from "../../lib/class-names";
import {
  BoldIcon,
  CodeIcon,
  FileTextIcon,
  GlobeIcon,
  ItalicIcon,
  LinkIcon,
  MessageCircleIcon,
  StrikethroughIcon,
} from "lucide-react";
import {
  type KeyboardEvent,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";

import { safeHref } from "./caret";
import { composing } from "./composing";
import { keyLabel } from "../page/more";
import { ariaKeys } from "../../lib/keys";

// The words the bubble says, in the reader's language.
export type FormatWord =
  | "bold"
  | "italic"
  | "strike"
  | "code"
  | "link.make"
  | "link.where"
  | "untitled";

// A page a link may name.
export interface LinkTarget {
  id: string;
  title: string;
}

// What the marks are said and a link is made with.
export interface Marks {
  t: (word: FormatWord) => string;
  // The live pages whose title holds `query`, newest first, at most
  // five.
  findPages: (query: string) => LinkTarget[];
}

// What the bubble makes of the words chosen, beside marking them.
interface Making {
  // Begins a comment on the words, wherever in the lines of the page
  // they are and whether the person may write there or not.
  comment?: {
    label: string;
    begin: (words: Range) => void;
  };
  // Makes a task of the words, which are in `line`.
  task?: {
    label: string;
    make: (words: string, line: HTMLElement) => void;
  };
}

// What a link is being made of: the words chosen, kept while the
// field that names the target has the focus.
interface Linking {
  range: Range;
  line: HTMLElement;
}

// Marks for the words chosen: shown only while text in a line that can
// carry marks is selected, above the selection, and gone the moment
// the selection is. Ctrl+B and Ctrl+I do the same without it. A link
// names a page by its title or the web by an address. An app that has no
// words for the marks leaves them out.
export function FormatBubble({
  t,
  findPages,
  task,
  comment,
}: Partial<Marks> & Making) {
  const words: Marks | undefined = t && findPages && { t, findPages };
  const [at, setAt] = useState<{
    x: number;
    y: number;
    // Whether the words are in one line that is written in.
    writes: boolean;
  } | null>(null);
  const [linking, setLinking] = useState<Linking | null>(null);
  const holding = useRef(false);
  const makes = !!words || !!task;
  const comments = !!comment;

  useEffect(() => {
    const follow = () => {
      if (holding.current) return;
      // A character being composed is shown as a selection by some
      // input methods; it is not words chosen.
      if (composing.on) return composing.after(follow, follow);
      const sel = getSelection();
      if (!sel || sel.isCollapsed || sel.rangeCount === 0) return setAt(null);
      const lineOf = (node: Node | null) =>
        (node instanceof Element ? node : node?.parentElement)?.closest(
          "[data-marks]",
        );
      const line = lineOf(sel.anchorNode);
      // The box of a comment is a line too, and no line of the page.
      if (!line || line.closest("[role=dialog]")) return setAt(null);
      const writes =
        makes &&
        line.matches("[contenteditable=true]") &&
        line.contains(sel.focusNode);
      const end = lineOf(sel.focusNode);
      if (!writes && !(comments && end?.closest("[data-block]")))
        return setAt(null);
      const rect = sel.getRangeAt(0).getBoundingClientRect();
      setAt({ x: rect.left + rect.width / 2, y: rect.top, writes });
    };
    document.addEventListener("selectionchange", follow);
    return () => document.removeEventListener("selectionchange", follow);
  }, [makes, comments]);

  const beginComment = () => {
    const sel = getSelection();
    if (!comment || !sel?.rangeCount) return;
    setAt(null);
    comment.begin(sel.getRangeAt(0));
  };
  // The comment's key, which needs no pointer: Ctrl+Alt+C on the words.
  const press = useEffectEvent((e: globalThis.KeyboardEvent) => {
    if (!at || !comment || e.isComposing) return;
    if (!(e.ctrlKey || e.metaKey) || !e.altKey || e.code !== "KeyC") return;
    e.preventDefault();
    beginComment();
  });
  useEffect(() => {
    const keys = (e: globalThis.KeyboardEvent) => press(e);
    addEventListener("keydown", keys);
    return () => removeEventListener("keydown", keys);
  }, []);

  // The words, while the focus is on the buttons.
  const kept = useRef<{ range: Range; line: HTMLElement } | null>(null);
  const bar = useRef<HTMLDivElement>(null);
  const back = () => {
    const was = kept.current;
    if (!was) return;
    kept.current = null;
    holding.current = false;
    was.line.focus();
    const sel = getSelection();
    sel?.removeAllRanges();
    sel?.addRange(was.range);
  };
  const buttons = () => [...(bar.current?.querySelectorAll("button") ?? [])];
  // Alt+F10 goes from the words to the buttons, as it does in other
  // editors' toolbars.
  const reach = useEffectEvent((e: globalThis.KeyboardEvent) => {
    if (e.key !== "F10" || !e.altKey || !at || linking) return;
    const sel = getSelection();
    const node = sel?.anchorNode;
    const el = node instanceof Element ? node : node?.parentElement;
    const line = el?.closest<HTMLElement>("[data-marks]");
    if (!sel?.rangeCount || !line) return;
    e.preventDefault();
    kept.current = { range: sel.getRangeAt(0).cloneRange(), line };
    holding.current = true;
    buttons()[0]?.focus();
  });
  useEffect(() => {
    const keys = (e: globalThis.KeyboardEvent) => reach(e);
    addEventListener("keydown", keys);
    return () => removeEventListener("keydown", keys);
  }, []);
  const steer = (e: KeyboardEvent) => {
    if (!kept.current) return;
    const all = buttons();
    const from = all.indexOf(e.target as HTMLButtonElement);
    if (from < 0) return;
    if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
      const step = e.key === "ArrowRight" ? 1 : all.length - 1;
      all[(from + step) % all.length].focus();
    } else if (e.key === "Escape") back();
    else return;
    e.preventDefault();
    e.stopPropagation();
  };

  if (!at) return null;

  const mark = (command: string) => {
    if (command === "code") {
      const text = getSelection()?.toString() ?? "";
      const div = document.createElement("div");
      div.textContent = text;
      document.execCommand(
        "insertHTML",
        false,
        `<code>${div.innerHTML}</code>`,
      );
    } else {
      document.execCommand(command);
    }
  };
  const startLink = () => {
    const sel = getSelection();
    if (!sel?.rangeCount) return;
    const range = sel.getRangeAt(0).cloneRange();
    const host = range.commonAncestorContainer;
    const el = host instanceof Element ? host : host.parentElement;
    const line = el?.closest<HTMLElement>("[data-marks]");
    if (!line) return;
    holding.current = true;
    setLinking({ range, line });
  };
  const endLink = (href?: string) => {
    const was = linking;
    holding.current = false;
    setLinking(null);
    if (!was) return;
    was.line.focus();
    const sel = getSelection();
    sel?.removeAllRanges();
    sel?.addRange(was.range);
    if (href) document.execCommand("createLink", false, href);
  };
  const marks =
    words && at.writes
      ? ([
          ["bold", BoldIcon, words.t("bold")],
          ["italic", ItalicIcon, words.t("italic")],
          ["strikeThrough", StrikethroughIcon, words.t("strike")],
          ["code", CodeIcon, words.t("code")],
        ] as const)
      : [];
  const makeTask = () => {
    const sel = getSelection();
    const node = sel?.anchorNode;
    const el = node instanceof Element ? node : node?.parentElement;
    const line = el?.closest<HTMLElement>("[data-marks]");
    if (!sel || !line) return;
    setAt(null);
    task?.make(sel.toString(), line);
  };

  return createPortal(
    <div
      ref={bar}
      role="toolbar"
      aria-keyshortcuts="Alt+F10"
      onKeyDown={steer}
      // A button pressed from the keyboard works on the words as one
      // pressed with a pointer does, with the focus in their line.
      onClickCapture={back}
      onBlur={(e) => {
        if (!kept.current || bar.current?.contains(e.relatedTarget)) return;
        kept.current = null;
        holding.current = false;
      }}
      style={{ left: at.x, top: at.y - 8 }}
      className="fixed z-50 flex -translate-x-1/2 -translate-y-full animate-in gap-0.5 rounded-lg border bg-popover p-0.5 shadow-md duration-100 fade-in-0"
      // Pressing a mark must not take the selection away; the link's
      // field is the one place that takes the focus.
      onMouseDown={(e) => {
        if (!(e.target instanceof HTMLInputElement)) e.preventDefault();
      }}
    >
      {linking && words ? (
        <LinkField done={endLink} {...words} />
      ) : (
        <>
          {comment && (
            <button
              type="button"
              onClick={beginComment}
              aria-keyshortcuts={ariaKeys("Control+Alt+C")}
              title={`${comment.label} (${keyLabel("c")})`}
              className="flex h-8 items-center gap-1.5 rounded-md px-2 text-sm hover:bg-muted touch:h-11"
            >
              <MessageCircleIcon className="size-4" />
              {comment.label}
            </button>
          )}
          {at.writes && task && (
            <button
              type="button"
              onClick={makeTask}
              className="flex h-8 items-center rounded-md px-2 text-sm hover:bg-muted touch:h-11"
            >
              {task.label}
            </button>
          )}
          {marks.map(([command, Icon, label]) => (
            <button
              key={command}
              type="button"
              aria-label={label}
              title={label}
              onClick={() => mark(command)}
              className={cn(
                "flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground touch:size-11",
              )}
            >
              <Icon className="size-4" />
            </button>
          ))}
          {words && at.writes && (
            <button
              type="button"
              aria-label={words.t("link.make")}
              title={words.t("link.make")}
              onClick={startLink}
              className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground touch:size-11"
            >
              <LinkIcon className="size-4" />
            </button>
          )}
        </>
      )}
    </div>,
    document.body,
  );
}

// Where the link goes: a page found by its title, or an address typed
// whole. Enter takes the first, Escape leaves the words as they were.
function LinkField({
  done,
  t,
  findPages,
}: Marks & { done: (href?: string) => void }) {
  const [q, setQ] = useState("");
  const [chosen, setChosen] = useState(0);
  const query = q.trim();
  const web = /^[\w-]+(\.[\w-]+)+(\/\S*)?$/.test(query)
    ? `https://${query}`
    : query;
  const pages = findPages(query);
  const targets: { href: string; label: string; page: boolean }[] = [
    ...(safeHref(web) ? [{ href: web, label: web, page: false }] : []),
    ...pages.map((p) => ({
      href: `#/p/${p.id}`,
      label: p.title || t("untitled"),
      page: true,
    })),
  ];
  const keys = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const n = targets.length || 1;
      setChosen((c) => (c + (e.key === "ArrowDown" ? 1 : n - 1)) % n);
    } else if (e.key === "Enter") {
      e.preventDefault();
      done(targets[chosen]?.href);
    } else if (e.key === "Escape") {
      e.preventDefault();
      done();
    }
  };
  return (
    <div className="flex w-72 flex-col p-1">
      <input
        autoFocus
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setChosen(0);
        }}
        onKeyDown={keys}
        onBlur={() => done()}
        placeholder={t("link.where")}
        aria-label={t("link.where")}
        className="h-8 rounded-md bg-transparent px-2 text-sm outline-none placeholder:text-muted-foreground"
      />
      {targets.length > 0 && (
        <ul role="listbox" className="mt-1 flex flex-col border-t pt-1">
          {targets.map((x, i) => (
            <li key={x.href} role="option" aria-selected={i === chosen}>
              <button
                type="button"
                onMouseDown={(e) => {
                  e.preventDefault();
                  done(x.href);
                }}
                className={cn(
                  "flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-sm hover:bg-muted touch:h-11",
                  i === chosen && "bg-muted",
                )}
              >
                {x.page ? (
                  <FileTextIcon className="size-4 shrink-0 text-muted-foreground" />
                ) : (
                  <GlobeIcon className="size-4 shrink-0 text-muted-foreground" />
                )}
                <span className="truncate">{x.label}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
