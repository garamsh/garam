import {
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  ChevronUpIcon,
  SearchIcon,
} from "lucide-react";
import {
  type Dispatch,
  type KeyboardEvent,
  type MouseEvent,
  type SetStateAction,
  useState,
} from "react";

import { Face } from "../arrivals/face";
import { PAGE_TAB, PAGE_TABS } from "../components/page-tabs";
import { cn } from "../lib/class-names";
import { rowPress } from "../lib/row-press";
import { openMore } from "../teams/context-menu";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Tabs, TabsList, TabsTrigger } from "../ui/tabs";
import { TaskMenu } from "./actions";
import { useEnv } from "./env";
import type { MoveKind, Sender, TaskSummary } from "./model";
import {
  type Column,
  NO_NARROW,
  type Narrow,
  narrowed,
  type Sort,
  sorted,
} from "./rows";
import { StageMark } from "./stage";

const PAGE = 50;

// The columns, and those of a narrow holder, which drops who asked and
// when it changed.
// On a narrow page the rows share the table's tracks, so that the
// title takes what the other columns' words leave; the due column goes
// first. A page wide enough that the title still has room beside them
// gives every column its own width.
const TRACKS =
  "grid gap-x-4 grid-cols-[auto_minmax(0,1fr)_fit-content(180px)_auto] @xl:grid-cols-[auto_minmax(0,1fr)_fit-content(180px)_fit-content(130px)_auto] @6xl:block";
const COLUMNS =
  "col-span-full grid grid-cols-subgrid items-center gap-4 px-3 @6xl:grid-cols-[168px_minmax(0,1fr)_180px_180px_130px_130px_28px]";
const DUE = "hidden @xl:flex";
const WIDE = "hidden @6xl:flex";

export function TaskTable({
  tasks,
  beside,
  partial,
  busy,
  narrow,
  setNarrow,
  open,
  move,
  remove,
}: {
  tasks: readonly TaskSummary[];
  // The organization's name, where the reader's own tasks are among
  // its tasks.
  beside?: string;
  // Not all of them were read, so none is counted or said to be missing.
  partial?: boolean;
  // The tasks a move of which is on its way.
  busy: ReadonlySet<string>;
  // What the list is narrowed to, kept by the screen: a new task
  // starts as the kind chosen here.
  narrow: Narrow;
  setNarrow: Dispatch<SetStateAction<Narrow>>;
  open: (id: string) => void;
  move: (task: TaskSummary, to: MoveKind) => void;
  remove: (task: TaskSummary) => void;
}) {
  const { t, when, due } = useEnv();
  const [done, setDone] = useState(false);
  const [chosen, setSort] = useState<Sort>();
  const [page, setPage] = useState(0);

  const tab = tasks.filter((task) => (task.stage === "done") === done);
  const sort = chosen ?? { by: done ? "changed" : "stage", down: done };
  const shown = sorted(narrowed(tab, narrow), sort);
  const pages = Math.max(1, Math.ceil(shown.length / PAGE));
  const at = Math.min(page, pages - 1);
  const rows = shown.slice(at * PAGE, (at + 1) * PAGE);
  const narrowBy = (part: Partial<Narrow>) => {
    setNarrow((was) => ({ ...was, ...part }));
    setPage(0);
  };
  const people = (of: (task: TaskSummary) => Sender) =>
    [...new Map(tab.map((task) => [of(task).id, of(task).name]))].sort((a, b) =>
      a[1].localeCompare(b[1]),
    );

  const head = (column: Column, className?: string) => {
    const Icon =
      sort.by !== column
        ? ChevronsUpDownIcon
        : sort.down
          ? ChevronDownIcon
          : ChevronUpIcon;
    return (
      <div
        role="columnheader"
        className={cn("flex min-w-0", className)}
        aria-sort={
          sort.by === column
            ? sort.down
              ? "descending"
              : "ascending"
            : undefined
        }
      >
        <button
          type="button"
          onClick={() =>
            setSort({ by: column, down: sort.by === column && !sort.down })
          }
          className={cn(
            "flex min-h-6 cursor-pointer items-center gap-1 rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring",
            sort.by === column && "font-semibold text-foreground",
          )}
        >
          {t(`taskPages.column.${column}`)}
          <Icon aria-hidden className="size-3" />
        </button>
      </div>
    );
  };

  return (
    <div className="@container flex min-w-0 flex-col">
      <Tabs
        value={done ? "done" : "open"}
        onValueChange={(value) => {
          setDone(value === "done");
          setNarrow(NO_NARROW);
          setSort(undefined);
          setPage(0);
        }}
      >
        <TabsList variant="line" className={PAGE_TABS}>
          {(["open", "done"] as const).map((key) => (
            <TabsTrigger key={key} value={key} className={PAGE_TAB}>
              {t(`taskPages.${key}`)}
              {!partial && (
                <span className="text-xs font-normal text-muted-foreground tabular-nums">
                  {
                    tasks.filter(
                      (task) => (task.stage === "done") === (key === "done"),
                    ).length
                  }
                </span>
              )}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <div className="mt-4 mb-3 flex flex-wrap items-center gap-2">
        <div className="relative max-w-120 min-w-48 flex-1">
          <SearchIcon
            aria-hidden
            className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            type="search"
            aria-label={t("taskPages.search")}
            placeholder={t("taskPages.search")}
            value={narrow.search}
            onChange={(event) => narrowBy({ search: event.target.value })}
            className="h-9 rounded-row pl-9 text-sm dark:bg-transparent"
          />
        </div>
        {!done && (
          <Filter
            label={t("taskPages.filter.stage")}
            value={narrow.stage}
            options={[...new Set(tab.map((task) => task.stage))].map(
              (stage) => [stage, t(`taskPages.stage.${stage}`)],
            )}
            onChange={(stage) => narrowBy({ stage })}
          />
        )}
        <Filter
          label={t("taskPages.filter.assignee")}
          value={narrow.assignee}
          options={people((task) => task.assignee)}
          onChange={(assignee) => narrowBy({ assignee })}
        />
        <Filter
          label={t("taskPages.filter.requester")}
          value={narrow.requester}
          options={people((task) => task.requestedBy)}
          onChange={(requester) => narrowBy({ requester })}
        />
        {beside !== undefined && (
          <Filter
            label={t("taskPages.kind")}
            value={narrow.kind}
            options={[
              ["org", beside],
              ["personal", t("taskPages.personal")],
            ]}
            onChange={(kind) => narrowBy({ kind })}
          />
        )}
        <div className="ml-auto flex items-center gap-1 text-sm text-muted-foreground tabular-nums">
          <span>
            {t("taskPages.range", {
              from: String(shown.length === 0 ? 0 : at * PAGE + 1),
              to: String(at * PAGE + rows.length),
              total: String(shown.length),
            })}
          </span>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("taskPages.previous")}
            disabled={at === 0}
            onClick={() => setPage(at - 1)}
          >
            <ChevronLeftIcon />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("taskPages.next")}
            disabled={at >= pages - 1}
            onClick={() => setPage(at + 1)}
          >
            <ChevronRightIcon />
          </Button>
        </div>
      </div>
      <div
        role="table"
        aria-label={t("taskPages.title")}
        onKeyDown={walk}
        className={TRACKS}
      >
        <div
          role="row"
          className={cn(
            COLUMNS,
            "h-9 border-y bg-muted/55 text-xs font-medium text-muted-foreground",
          )}
        >
          {head("stage")}
          {head("title")}
          {head("assignee")}
          {head("requester", WIDE)}
          {head("due", DUE)}
          {head("changed", WIDE)}
          <div role="columnheader" />
        </div>
        {rows.map((task) => (
          <div
            key={task.id}
            role="row"
            aria-busy={busy.has(task.id)}
            data-share-at={task.id}
            onClick={rowPress(() => open(task.id))}
            onContextMenu={openMore}
            className={cn(
              COLUMNS,
              "h-11 cursor-pointer border-b text-sm hover:bg-muted/60 data-asked:bg-muted",
              busy.has(task.id) && "opacity-50",
            )}
          >
            <div role="cell" className="min-w-0">
              <StageMark stage={task.stage} start={task.start} />
            </div>
            <div role="cell" className="flex min-w-0 items-center gap-2">
              <button
                type="button"
                data-row={task.id}
                onClick={() => open(task.id)}
                className="min-w-0 truncate rounded-sm text-left font-choice outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                {task.title || t("taskPages.untitled")}
              </button>
              {beside !== undefined && task.personal && (
                <span className="shrink-0 rounded-md bg-muted px-2 text-caption leading-5 font-medium text-muted-foreground">
                  {t("taskPages.personal")}
                </span>
              )}
            </div>
            <Person person={task.assignee} />
            <Person person={task.requestedBy} className={WIDE} />
            <div role="cell" className={cn("min-w-0 truncate", DUE)}>
              {task.due && due(task.due)}
            </div>
            <div
              role="cell"
              className={cn("truncate text-muted-foreground", WIDE)}
            >
              {when(task.changed)}
            </div>
            <div role="cell" className="flex justify-end">
              <TaskMenu
                task={task}
                move={(to) => move(task, to)}
                remove={() => remove(task)}
              />
            </div>
          </div>
        ))}
      </div>
      {shown.length === 0 && !(partial && tab.length === 0) && (
        <p
          role="note"
          className="px-3 py-6 text-center text-sm text-muted-foreground"
        >
          {t(tab.length === 0 ? "taskPages.empty" : "taskPages.noMatch")}
        </p>
      )}
    </div>
  );
}

// Up and Down move between the tasks, Home and End to the first and the
// last, and the menu's keys open the one's ⋯.
export function walk(event: KeyboardEvent<HTMLDivElement>) {
  const lines = [
    ...event.currentTarget.querySelectorAll<HTMLElement>("[data-row]"),
  ];
  const at = lines.indexOf(event.target as HTMLElement);
  if (at < 0) return;
  if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) {
    openMore(
      {
        currentTarget: lines[at],
        preventDefault: () => event.preventDefault(),
      } as unknown as MouseEvent<HTMLElement>,
      lines[at].closest('[role="row"], [data-line]'),
    );
    return;
  }
  const next = {
    ArrowUp: at - 1,
    ArrowDown: at + 1,
    Home: 0,
    End: lines.length - 1,
  }[event.key];
  if (next === undefined) return;
  event.preventDefault();
  lines[next]?.focus();
}

function Person({ person, className }: { person: Sender; className?: string }) {
  return (
    <div
      role="cell"
      className={cn("flex min-w-0 items-center gap-2", className)}
    >
      <Face sender={person} size={24} />
      <span className="truncate">{person.name}</span>
    </div>
  );
}

// One of the filters over the list, which says what is chosen.
export function Filter({
  label,
  value,
  options,
  onChange,
  plain,
}: {
  // Without a frame around it.
  plain?: boolean;
  label: string;
  value: string;
  options: [string, string][];
  onChange: (value: string) => void;
}) {
  const { t } = useEnv();
  const chosen = options.find(([option]) => option === value)?.[1];
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant={plain ? "ghost" : "outline"}
          className={cn(
            "h-9 rounded-row pr-2 pl-3 text-sm font-normal",
            plain && "h-8 rounded-full border-0 pr-0 text-muted-foreground",
            chosen && "border-foreground font-choice text-foreground",
          )}
        >
          {chosen ?? label}
          <ChevronDownIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        <DropdownMenuRadioGroup value={value} onValueChange={onChange}>
          <DropdownMenuRadioItem value="">
            {t("taskPages.filter.any")}
          </DropdownMenuRadioItem>
          {options.map(([option, word]) => (
            <DropdownMenuRadioItem key={option} value={option}>
              {word}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
