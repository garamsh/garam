import { cn } from "../../lib/class-names";
import {
  BotIcon,
  CalendarDaysIcon,
  CheckSquareIcon,
  Columns2Icon,
  Columns3Icon,
  CircleArrowRightIcon,
  FilePlusIcon,
  FileUpIcon,
  Heading1Icon,
  Heading2Icon,
  Heading3Icon,
  KanbanSquareIcon,
  LightbulbIcon,
  LinkIcon,
  ListIcon,
  ListOrderedIcon,
  type LucideIcon,
  MinusIcon,
  PencilLineIcon,
  QuoteIcon,
  RowsIcon,
  TableIcon,
  TypeIcon,
} from "lucide-react";
import { useEffect, useMemo, useRef } from "react";
import { createPortal } from "react-dom";

import { MARKDOWN_KEY, VIEW_KEYS, VIEWS } from "./keys";
import type { BlockType, ViewType } from "../port/model";
import { keys } from "../../lib/keys";

export type SlashChoice =
  | { kind: "block"; type: BlockType }
  | { kind: "columns"; count: 2 | 3 }
  | { kind: "view"; view: ViewType }
  | { kind: "link"; page?: string }
  | { kind: "subpage"; title?: string }
  | { kind: "bot"; bot: string }
  | { kind: "task" }
  | { kind: "file" }
  | { kind: "extra"; id: string; run: SlashExtra["run"] };

// A line the app adds for what a page's lines cannot make or ask here:
// it is run once the / and its words have left the line. What it makes
// that the page is to link, it hands to made.
export interface SlashExtra {
  id: string;
  label: string;
  // Further words it is found by, in either language.
  also: string;
  icon: LucideIcon;
  group: "slash.bots" | "slash.links";
  run: (made: (id: string, name: string) => void) => void;
}

// The words the menu says, in the reader's language: the messages file
// of each app holds them.
export type SlashWord =
  | "slash.bots"
  | "slash.blocks"
  | "slash.collections"
  | "slash.links"
  | "block.bot"
  | "block.p"
  | "block.h1"
  | "block.h2"
  | "block.h3"
  | "block.todo"
  | "block.bullet"
  | "block.number"
  | "block.quote"
  | "block.note"
  | "slash.two"
  | "slash.three"
  | "block.divider"
  | "block.canvas"
  | "view.table"
  | "view.board"
  | "view.calendar"
  | "view.list"
  | "block.link"
  | "block.subpage"
  | "block.file"
  | "commands"
  | "nothingFound";

interface Item {
  group: SlashWord;
  // What the line says, or its words where the app has them.
  word?: SlashWord;
  label?: string;
  icon: LucideIcon;
  // Further words it is found by, in either language.
  also: string;
  choice: SlashChoice;
}

// Handing work to a bot comes first: it is what garam adds.
const ITEMS: Item[] = [
  {
    group: "slash.bots",
    word: "block.bot",
    icon: BotIcon,
    also: "bot ai ask agent 봇",
    choice: { kind: "bot", bot: "" },
  },
  {
    group: "slash.blocks",
    word: "block.p",
    icon: TypeIcon,
    also: "text p",
    choice: { kind: "block", type: "p" },
  },
  {
    group: "slash.blocks",
    word: "block.h1",
    icon: Heading1Icon,
    also: "h1 #",
    choice: { kind: "block", type: "h1" },
  },
  {
    group: "slash.blocks",
    word: "block.h2",
    icon: Heading2Icon,
    also: "h2 ##",
    choice: { kind: "block", type: "h2" },
  },
  {
    group: "slash.blocks",
    word: "block.h3",
    icon: Heading3Icon,
    also: "h3 ###",
    choice: { kind: "block", type: "h3" },
  },
  {
    group: "slash.blocks",
    word: "block.todo",
    icon: CheckSquareIcon,
    also: "todo task check 체크",
    choice: { kind: "block", type: "todo" },
  },
  {
    group: "slash.blocks",
    word: "block.bullet",
    icon: ListIcon,
    also: "ul list -",
    choice: { kind: "block", type: "bullet" },
  },
  {
    group: "slash.blocks",
    word: "block.number",
    icon: ListOrderedIcon,
    also: "ol 1.",
    choice: { kind: "block", type: "number" },
  },
  {
    group: "slash.blocks",
    word: "block.quote",
    icon: QuoteIcon,
    also: "quote >",
    choice: { kind: "block", type: "quote" },
  },
  {
    group: "slash.blocks",
    word: "block.note",
    icon: LightbulbIcon,
    also: "note callout tip 알림",
    choice: { kind: "block", type: "note" },
  },
  {
    group: "slash.blocks",
    word: "slash.two",
    icon: Columns2Icon,
    also: "columns 2 칸 단",
    choice: { kind: "columns", count: 2 },
  },
  {
    group: "slash.blocks",
    word: "slash.three",
    icon: Columns3Icon,
    also: "columns 3 칸 단",
    choice: { kind: "columns", count: 3 },
  },
  {
    group: "slash.blocks",
    word: "block.divider",
    icon: MinusIcon,
    also: "hr --- line 줄",
    choice: { kind: "block", type: "divider" },
  },
  {
    group: "slash.blocks",
    word: "block.canvas",
    icon: PencilLineIcon,
    also: "canvas draw sketch 캔버스 그림 그리기",
    choice: { kind: "block", type: "canvas" },
  },
  {
    group: "slash.collections",
    word: "view.table",
    icon: TableIcon,
    also: "table 테이블 database",
    choice: { kind: "view", view: "table" },
  },
  {
    group: "slash.collections",
    word: "view.board",
    icon: KanbanSquareIcon,
    also: "board kanban 칸반",
    choice: { kind: "view", view: "board" },
  },
  {
    group: "slash.collections",
    word: "view.calendar",
    icon: CalendarDaysIcon,
    also: "calendar 달력 일정",
    choice: { kind: "view", view: "calendar" },
  },
  {
    group: "slash.collections",
    word: "view.list",
    icon: RowsIcon,
    also: "list",
    choice: { kind: "view", view: "list" },
  },
  {
    group: "slash.links",
    word: "block.link",
    icon: LinkIcon,
    also: "link page mention 링크",
    choice: { kind: "link" },
  },
  {
    group: "slash.links",
    word: "block.subpage",
    icon: FilePlusIcon,
    also: "page sub new 페이지",
    choice: { kind: "subpage" },
  },
  {
    group: "slash.links",
    word: "block.file",
    icon: FileUpIcon,
    also: "file attach upload 파일 첨부",
    choice: { kind: "file" },
  },
];

const sayOf = (item: Item, t: (word: SlashWord) => string) =>
  item.label ?? (item.word ? t(item.word) : "");

// The key that makes the same thing without the menu: the Markdown a
// line starts with, or the view's Ctrl+Alt digit.
const keyOf = (choice: SlashChoice): string | undefined =>
  choice.kind === "block"
    ? MARKDOWN_KEY[choice.type]
    : choice.kind === "view"
      ? keys(VIEW_KEYS[VIEWS.indexOf(choice.view)]!)
      : undefined;

// The commands / opens where the caret is, narrowed as the person
// types; Up, Down and Enter choose, Escape closes.
export function SlashMenu({
  query,
  rect,
  chosen,
  bot,
  task,
  omit,
  files,
  inColumn,
  extras,
  t,
  choose,
  close,
}: {
  query: string;
  rect: DOMRect;
  chosen: number;
  // The bot a task is handed to; with none, the menu has no such line.
  bot?: string;
  // What the line that begins a task says; with none there is no such
  // line.
  task?: string;
  // The kinds of line not offered.
  omit?: BlockType[];
  // Whether this page keeps files; where not, there is no such line.
  files?: boolean;
  // Whether the line stands in a column, where no columns are made.
  inColumn?: boolean;
  extras?: SlashExtra[];
  t: (word: SlashWord) => string;
  choose: (choice: SlashChoice) => void;
  close: () => void;
}) {
  const list = useRef<HTMLDivElement>(null);
  const items = useMemo(() => {
    const begin: Item[] = task
      ? [
          {
            group: "slash.blocks",
            label: task,
            icon: CircleArrowRightIcon,
            also: "task 할 일 태스크",
            choice: { kind: "task" },
          },
        ]
      : [];
    const rest = ITEMS.filter(
      (item) =>
        (bot || item.choice.kind !== "bot") &&
        (files || item.choice.kind !== "file") &&
        !(inColumn && item.choice.kind === "columns") &&
        !(item.choice.kind === "block" && omit?.includes(item.choice.type)),
    ).map((item) =>
      item.choice.kind === "bot"
        ? { ...item, choice: { kind: "bot" as const, bot: bot ?? "" } }
        : item,
    );
    const added = (group: SlashExtra["group"]): Item[] =>
      (extras ?? [])
        .filter((x) => x.group === group)
        .map((x) => ({
          group,
          label: x.label,
          icon: x.icon,
          also: x.also,
          choice: { kind: "extra", id: x.id, run: x.run },
        }));
    // The bots' group stays first and whole.
    const at = rest.findIndex((item) => item.group === "slash.blocks");
    return [
      ...rest.slice(0, at),
      ...added("slash.bots"),
      ...begin,
      ...rest.slice(at),
      ...added("slash.links"),
    ];
  }, [bot, omit, files, inColumn, task, extras]);
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return items;
    return items.filter((item) =>
      `${sayOf(item, t)} ${item.also}`.toLowerCase().includes(q),
    );
  }, [query, items, t]);
  const at = shown.length
    ? ((chosen % shown.length) + shown.length) % shown.length
    : 0;

  useEffect(() => {
    const pick = () => {
      if (shown[at]) choose(shown[at].choice);
      else close();
    };
    document.addEventListener("slash-choose", pick);
    return () => document.removeEventListener("slash-choose", pick);
  }, [shown, at, choose, close]);

  useEffect(() => {
    list.current
      ?.querySelector(`[data-index="${at}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }, [at]);

  useEffect(() => {
    if (query.length > 24 || (query && !shown.length && query.endsWith(" ")))
      close();
  }, [query, shown.length, close]);

  const below = rect.bottom + 320 < window.innerHeight;
  return createPortal(
    <div
      ref={list}
      role="listbox"
      aria-label={t("commands")}
      style={{
        left: Math.min(rect.left, window.innerWidth - 296),
        top: below ? rect.bottom + 6 : undefined,
        bottom: below ? undefined : window.innerHeight - rect.top + 6,
      }}
      onMouseDown={(e) => e.preventDefault()}
      className="fixed z-50 max-h-80 w-72 animate-in overflow-y-auto rounded-lg bg-popover p-1 text-sm text-popover-foreground shadow-lg ring-1 ring-foreground/10 duration-100 fade-in-0"
    >
      {shown.length === 0 && (
        <p className="px-2 py-1.5 text-muted-foreground">{t("nothingFound")}</p>
      )}
      {shown.map((item, i) => {
        const Icon = item.icon;
        const head = i === 0 || shown[i - 1].group !== item.group;
        return (
          <div
            key={
              item.choice.kind === "extra"
                ? item.choice.id
                : (item.word ?? item.choice.kind)
            }
          >
            {head && (
              <p className="px-2 pt-2 pb-1 text-xs text-muted-foreground">
                {t(item.group)}
              </p>
            )}
            <button
              type="button"
              role="option"
              aria-selected={i === at}
              data-index={i}
              onClick={() => choose(item.choice)}
              className={cn(
                "flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left touch:min-h-11",
                i === at
                  ? "bg-accent text-accent-foreground"
                  : "hover:bg-muted",
              )}
            >
              <span className="flex size-7 items-center justify-center rounded-md border bg-background">
                <Icon className="size-4" />
              </span>
              <span className="flex-1">{sayOf(item, t)}</span>
              {keyOf(item.choice) && (
                <kbd className="font-sans text-xs text-muted-foreground">
                  {keyOf(item.choice)}
                </kbd>
              )}
            </button>
          </div>
        );
      })}
    </div>,
    document.body,
  );
}
