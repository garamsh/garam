import { SearchIcon, SlidersHorizontalIcon, XIcon } from "lucide-react";
import { type Dispatch, Fragment, type SetStateAction, useState } from "react";

import { cn } from "../lib/class-names";
import { rowPress } from "../lib/row-press";
import { openMore } from "../teams/context-menu";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Tabs, TabsList, TabsTrigger } from "../ui/tabs";
import { TaskMenu } from "./actions";
import { useEnv } from "./env";
import { Filter, walk } from "./list";
import type { MoveKind, Sender, TaskSummary } from "./model";
import { holders, type Narrow, NO_NARROW, narrowed, sorted } from "./rows";
import { TaskRow } from "./task-row";

// How many lines are drawn before more are asked for.
const LINES = 50;

// The groups of what is open, the reader's turn first.
const GROUPS = ["yours", "doing", "delivered", "waiting"] as const;

const PILL =
  "h-8 flex-none rounded-full border-0 px-3 text-sm data-[state=active]:bg-muted data-[state=active]:font-semibold data-[state=active]:shadow-none";

/**
 * Every task as lines: what is open, grouped by how it stands, and what
 * is done, the latest first.
 */
export function TaskOverview({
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
  beside?: string;
  // Not all of them were read, so none is counted or said to be missing.
  partial?: boolean;
  busy: ReadonlySet<string>;
  narrow: Narrow;
  setNarrow: Dispatch<SetStateAction<Narrow>>;
  open: (id: string) => void;
  move: (task: TaskSummary, to: MoveKind) => void;
  remove: (task: TaskSummary) => void;
}) {
  const { t } = useEnv();
  const [done, setDone] = useState(false);
  const [limit, setLimit] = useState(LINES);
  const [searching, setSearching] = useState(false);

  const tab = tasks.filter((task) => (task.stage === "done") === done);
  const matching = sorted(
    narrowed(tab, narrow),
    done ? { by: "changed", down: true } : { by: "due", down: false },
  );
  const groups = done
    ? [{ stage: "done" as const, all: matching }]
    : GROUPS.map((stage) => ({
        stage,
        all: matching.filter((task) => task.stage === stage),
      })).filter((group) => group.all.length > 0);
  // The lines of the groups above each one, which the limit counts too.
  const drawn = groups.map((group, at) => {
    const above = groups
      .slice(0, at)
      .reduce((sum, one) => sum + one.all.length, 0);
    return { ...group, rows: group.all.slice(0, Math.max(0, limit - above)) };
  });

  const narrowBy = (part: Partial<Narrow>) => {
    setNarrow((was) => ({ ...was, ...part }));
    setLimit(LINES);
  };
  const people = (of: (task: TaskSummary) => readonly Sender[]) =>
    [...new Map(tab.flatMap(of).map((one) => [one.id, one.name]))].sort(
      (a, b) => a[1].localeCompare(b[1]),
    );
  const closeSearch = () => {
    setSearching(false);
    narrowBy({ search: "" });
  };
  // What is chosen behind the button, each said beside it.
  const more: [
    part: "requester" | "kind",
    label: string,
    [string, string][],
  ][] = [
    [
      "requester",
      t("taskPages.filter.requester"),
      people((task) => [task.requestedBy]),
    ],
  ];
  if (beside !== undefined)
    more.push([
      "kind",
      t("taskPages.kind"),
      [
        ["org", beside],
        ["personal", t("taskPages.personal")],
      ],
    ]);
  const chosen = more.flatMap(([part, , options]) =>
    options
      .filter(([option]) => option === narrow[part])
      .map(([, word]) => [part, word] as const),
  );
  const line = (task: TaskSummary) => (
    <div
      key={task.id}
      data-line
      aria-busy={busy.has(task.id)}
      onClick={rowPress(() => open(task.id))}
      onContextMenu={openMore}
      className={cn(
        "group relative rounded-xl hover:bg-muted",
        busy.has(task.id) && "opacity-50",
      )}
    >
      <TaskRow
        task={task}
        open={open}
        // The menu's place is kept, so nothing moves as it appears.
        className="gap-4 rounded-xl pr-11"
        badge={
          beside !== undefined && task.personal
            ? t("taskPages.personal")
            : undefined
        }
      />
      <span className="absolute top-1/2 right-3 -translate-y-1/2 opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 has-data-[state=open]:opacity-100">
        <TaskMenu
          task={task}
          move={(to) => move(task, to)}
          remove={() => remove(task)}
        />
      </span>
    </div>
  );

  return (
    <div className="@container flex min-w-0 flex-col">
      {searching ? (
        <div className="flex h-9 items-center gap-1">
          <Input
            type="search"
            autoFocus
            aria-label={t("taskPages.search")}
            placeholder={t("taskPages.search")}
            value={narrow.search}
            onChange={(event) => narrowBy({ search: event.target.value })}
            onKeyDown={(event) => {
              // Not while a syllable is being composed, which Escape ends.
              if (event.key === "Escape" && !event.nativeEvent.isComposing) {
                event.preventDefault();
                closeSearch();
              }
            }}
            className="h-9 rounded-row text-sm dark:bg-transparent"
          />
          <Button
            variant="ghost"
            size="icon"
            className="text-muted-foreground"
            aria-label={t("taskPages.search.close")}
            onClick={closeSearch}
          >
            <XIcon />
          </Button>
        </div>
      ) : (
        <div className="flex min-h-9 flex-wrap items-center gap-1">
          <Tabs
            value={done ? "done" : "open"}
            onValueChange={(value) => {
              setDone(value === "done");
              setNarrow(NO_NARROW);
              setLimit(LINES);
            }}
          >
            <TabsList className="gap-1 bg-transparent p-0">
              <TabsTrigger value="open" className={PILL}>
                {t("taskPages.board.open")}
              </TabsTrigger>
              <TabsTrigger value="done" className={PILL}>
                {t("taskPages.done")}
              </TabsTrigger>
            </TabsList>
          </Tabs>
          <div className="ml-auto flex flex-wrap items-center justify-end gap-1">
            <Filter
              plain
              label={t("taskPages.filter.assignee")}
              value={narrow.assignee}
              options={people(holders)}
              onChange={(assignee) => narrowBy({ assignee })}
            />
            {!done && (
              <Filter
                plain
                label={t("taskPages.filter.stage")}
                value={narrow.stage}
                options={GROUPS.filter((stage) =>
                  tab.some((task) => task.stage === stage),
                ).map((stage) => [stage, t(`taskPages.stage.${stage}`)])}
                onChange={(stage) => narrowBy({ stage })}
              />
            )}
            {chosen.map(([part, word]) => (
              <Button
                key={part}
                variant="outline"
                className="h-9 rounded-row border-foreground pr-2 pl-3 text-sm font-choice"
                aria-label={t("taskPages.filter.clear", { name: word })}
                onClick={() => narrowBy({ [part]: "" })}
              >
                {word}
                <XIcon aria-hidden />
              </Button>
            ))}
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-muted-foreground"
                  aria-label={t("taskPages.filter.more")}
                >
                  <SlidersHorizontalIcon />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {more.map(([part, label, options], index) => (
                  <Fragment key={part}>
                    {index > 0 && <DropdownMenuSeparator />}
                    <DropdownMenuLabel>{label}</DropdownMenuLabel>
                    <DropdownMenuRadioGroup
                      value={narrow[part]}
                      onValueChange={(value) => narrowBy({ [part]: value })}
                    >
                      <DropdownMenuRadioItem value="">
                        {t("taskPages.filter.any")}
                      </DropdownMenuRadioItem>
                      {options.map(([option, word]) => (
                        <DropdownMenuRadioItem key={option} value={option}>
                          {word}
                        </DropdownMenuRadioItem>
                      ))}
                    </DropdownMenuRadioGroup>
                  </Fragment>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
            <Button
              variant="ghost"
              size="icon"
              className="text-muted-foreground"
              aria-label={t("taskPages.search")}
              onClick={() => setSearching(true)}
            >
              <SearchIcon />
            </Button>
          </div>
        </div>
      )}
      <div onKeyDown={walk} className="-mx-3">
        {drawn.map(
          (group) =>
            group.rows.length > 0 && (
              <section
                key={group.stage}
                aria-label={t(`taskPages.stage.${group.stage}`)}
                className="mt-4"
              >
                {!done && (
                  <h2 className="mb-1 flex items-baseline gap-2 px-3 text-name font-bold">
                    {t(`taskPages.stage.${group.stage}`)}
                    {!partial && (
                      <span className="text-sm font-normal text-muted-foreground tabular-nums">
                        {group.all.length}
                      </span>
                    )}
                  </h2>
                )}
                {group.rows.map(line)}
              </section>
            ),
        )}
      </div>
      {matching.length > limit && (
        <Button
          variant="ghost"
          className="mt-2 self-start text-sm text-muted-foreground"
          onClick={() => setLimit(limit + LINES)}
        >
          {t("taskPages.next")}
        </Button>
      )}
      {matching.length === 0 && !(partial && tab.length === 0) && (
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
