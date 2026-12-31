import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { Input } from "@garam/design/ui/input";
import {
  BanIcon,
  CheckIcon,
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  ChevronUpIcon,
  CircleCheckIcon,
  CirclePauseIcon,
  ClockIcon,
  EllipsisIcon,
  GitBranchIcon,
  GlobeIcon,
  type LucideIcon,
  MessageCircleIcon,
  SearchIcon,
  TriangleAlertIcon,
} from "lucide-react";
import { type ReactNode, useState } from "react";

import { HubAvatar } from "../components/HubAvatar";
import type { AutomationRow } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { cn } from "@garam/design/lib/class-names";
import { rowPress } from "@garam/design/lib/row-press";
import {
  jobWords,
  keyOf,
  nextRun,
  once,
  type StartedBy,
  startedBy,
  STARTS,
  STATES,
  whenWords,
} from "./automationRows";

export const KIND_ICONS: Record<StartedBy, LucideIcon> = {
  time: ClockIcon,
  message: MessageCircleIcon,
  github: GitBranchIcon,
  request: GlobeIcon,
};

const STATE_ICONS: Record<string, [LucideIcon, string]> = {
  on: [CircleCheckIcon, "text-ok"],
  waiting: [ClockIcon, "text-muted-foreground"],
  off: [BanIcon, "text-muted-foreground"],
  held: [TriangleAlertIcon, "text-muted-foreground"],
  failed: [TriangleAlertIcon, "text-danger"],
  done: [CheckIcon, "text-muted-foreground"],
  stopped: [CirclePauseIcon, "text-muted-foreground"],
};

export function StateMark({ state }: { state: string }) {
  const t = useT();
  const [Icon, tone] = STATE_ICONS[state] ?? STATE_ICONS.off;
  const word = STATES[state];
  return (
    <span className="flex items-center gap-2 font-medium whitespace-nowrap">
      <Icon aria-hidden className={cn("size-4", tone)} />
      <span className={cn(state === "failed" && "text-danger", tone)}>
        {word ? t(word) : state}
      </span>
    </span>
  );
}

export function OnceBadge() {
  const t = useT();
  return (
    <Badge variant="outline" className="font-normal text-muted-foreground">
      {t("automations.once")}
    </Badge>
  );
}

// One thing a row can be told to do, offered by its ⋯ and its right
// click alike.
export interface RowAct {
  label: string;
  icon: LucideIcon;
  destructive?: boolean;
  act: () => void;
}

const PAGE = 50;

// The rows' grounds are opaque, so the pinned column hides what scrolls
// under it.
const SHADE =
  "bg-[color-mix(in_oklab,var(--color-muted)_40%,var(--color-background))]";
const HOVER =
  "hover:bg-[color-mix(in_oklab,var(--color-muted)_40%,var(--color-background))]";
const CHOSEN =
  "bg-[color-mix(in_oklab,var(--color-primary)_5%,var(--color-background))]";
// A narrow table has no column for the next run: it is said under when the
// row starts, which leaves the bot's name and its job room to be read.
const WIDE_ONLY = "@max-5xl:hidden";
// The ⋯ stays in sight where the table is wider than the screen.
const PINNED = "sticky right-0 z-20 bg-inherit";

type Column = "bot" | "when" | "job" | "state" | "next";

function Filter({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: [string, string][];
  onChange: (value: string) => void;
}) {
  const t = useT();
  const chosen = options.find(([option]) => option === value)?.[1];
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="lg"
          aria-label={label}
          className={cn(chosen && "border-foreground font-semibold")}
        >
          {chosen ?? label}
          <ChevronDownIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        <DropdownMenuRadioGroup value={value} onValueChange={onChange}>
          <DropdownMenuRadioItem value="">
            {t("automations.any")}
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

// The one list of what starts bots by themselves: automations, each
// bot's new messages and the waits bots made. Only an automation is
// picked for deleting with others.
export function AutomationList({
  rows,
  names,
  hideBot,
  action,
  open,
  acts,
  removeMany,
}: {
  rows: AutomationRow[];
  names: (id: string) => string;
  // On a bot's own screen every row is that bot's.
  hideBot?: boolean;
  // What stands at the end of the search line.
  action?: ReactNode;
  open: (row: AutomationRow) => void;
  acts: (row: AutomationRow) => RowAct[];
  removeMany: (rows: AutomationRow[]) => void;
}) {
  const t = useT();
  const format = useFormat();
  const [search, setSearch] = useState("");
  const [bot, setBot] = useState("");
  const [kind, setKind] = useState("");
  const [state, setState] = useState("");
  const [sort, setSort] = useState<{ by: Column; down: boolean }>({
    by: "next",
    down: false,
  });
  const [page, setPage] = useState(0);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [menu, setMenu] = useState<string>();

  const botName = (row: AutomationRow) =>
    row.bot ? names(row.bot) : (row.automation?.id ?? "");
  const said = (row: AutomationRow) => ({
    bot: botName(row),
    when: whenWords(t, format, row),
    job: jobWords(t, row),
    next: nextRun(t, format, row),
  });
  const cells = new Map(rows.map((row) => [keyOf(row), said(row)]));
  const cell = (row: AutomationRow) => cells.get(keyOf(row))!;
  const sorted = (row: AutomationRow) => {
    if (sort.by === "next") return cell(row).next.at;
    if (sort.by === "job") return cell(row).job.text;
    if (sort.by === "state") {
      const word = STATES[row.state];
      return word ? t(word) : row.state;
    }
    return cell(row)[sort.by];
  };
  const needle = search.trim().toLowerCase();
  const shown = rows
    .filter((row) => {
      const { bot: name, job } = cell(row);
      return (
        [hideBot ? "" : name, job.text].some((text) =>
          text.toLowerCase().includes(needle),
        ) &&
        (bot === "" || row.bot === bot) &&
        (kind === "" || startedBy(row) === kind) &&
        (state === "" || row.state === state)
      );
    })
    .sort((a, b) => {
      const [x, y] = [sorted(a), sorted(b)];
      // What has no next run stays last either way.
      if (sort.by === "next" && (!x || !y)) return !x ? (y ? 1 : 0) : -1;
      return x.localeCompare(y) * (sort.down ? -1 : 1);
    });
  const pages = Math.max(1, Math.ceil(shown.length / PAGE));
  const at = Math.min(page, pages - 1);
  const onPage = shown.slice(at * PAGE, (at + 1) * PAGE);
  const pickable = onPage.filter((row) => row.automation);
  const picked = pickable.filter((row) => chosen.has(keyOf(row))).length;
  // A row a filter hides is not deleted with the rest.
  const selected = shown.filter((row) => chosen.has(keyOf(row)));

  const narrow = (set: (value: string) => void) => (value: string) => {
    set(value);
    setPage(0);
  };
  const toggle = (keys: string[], on: boolean) =>
    setChosen((was) => {
      const next = new Set(was);
      for (const key of keys) {
        if (on) next.add(key);
        else next.delete(key);
      }
      return next;
    });

  const head = (column: Column, label: string, className?: string) => {
    const Icon =
      sort.by !== column
        ? ChevronsUpDownIcon
        : sort.down === (column === "next")
          ? ChevronUpIcon
          : ChevronDownIcon;
    return (
      <th
        className={cn("px-3 text-left font-normal", className)}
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
            "inline-flex min-h-6 cursor-pointer items-center gap-1 whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ring",
            sort.by === column && "font-semibold text-foreground",
          )}
        >
          {label}
          <Icon aria-hidden className="size-3.5" />
        </button>
      </th>
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-0 flex-1 md:w-[30rem] md:flex-none">
          <SearchIcon
            aria-hidden
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            type="search"
            value={search}
            onChange={(event) => narrow(setSearch)(event.target.value)}
            aria-label={t(
              hideBot ? "automations.searchJob" : "automations.search",
            )}
            placeholder={t(
              hideBot ? "automations.searchJob" : "automations.search",
            )}
            className="h-9 pl-9"
          />
        </div>
        {!hideBot && (
          <Filter
            label={t("automations.bot")}
            value={bot}
            options={[...new Set(rows.map((row) => row.bot))]
              .filter((id) => id !== "")
              .map((id): [string, string] => [id, names(id)])}
            onChange={narrow(setBot)}
          />
        )}
        <Filter
          label={t("automations.when")}
          value={kind}
          options={STARTS.map(([by, word]): [string, string] => [by, t(word)])}
          onChange={narrow(setKind)}
        />
        <Filter
          label={t("automations.state")}
          value={state}
          options={Object.entries(STATES).map(
            ([one, word]): [string, string] => [one, t(word!)],
          )}
          onChange={narrow(setState)}
        />
        {selected.length > 0 && (
          <>
            <span className="text-sm text-muted-foreground">
              {t("automations.selected", { count: selected.length })}
            </span>
            <Button
              variant="outline"
              size="lg"
              onClick={() => removeMany(selected)}
            >
              {t("automations.remove")}
            </Button>
          </>
        )}
        <div className="ml-auto flex items-center gap-2">
          {/* A caller's action takes the pager's place while one page
              holds everything. */}
          {(!action || pages > 1) && (
            <div className="flex items-center gap-1 text-sm text-muted-foreground">
              <span>
                {t("automations.range", {
                  from: shown.length === 0 ? 0 : at * PAGE + 1,
                  to: at * PAGE + onPage.length,
                  total: shown.length,
                })}
              </span>
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("automations.previous")}
                disabled={at === 0}
                onClick={() => setPage(at - 1)}
              >
                <ChevronLeftIcon />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("automations.following")}
                disabled={at >= pages - 1}
                onClick={() => setPage(at + 1)}
              >
                <ChevronRightIcon />
              </Button>
            </div>
          )}
          {action}
        </div>
      </div>
      {shown.length === 0 ? (
        <p className="px-3 py-5 text-sm text-muted-foreground">
          {t("automations.noneFound")}
        </p>
      ) : (
        <div className="@container overflow-x-auto">
          <table
            aria-label={t("automations.title")}
            className="w-full min-w-xl table-fixed border-y text-sm"
          >
            <thead className="text-muted-foreground">
              <tr className={cn("h-9 border-b", SHADE)}>
                <th className="w-8 px-3 text-left">
                  <input
                    type="checkbox"
                    aria-label={t("automations.selectAll")}
                    className="block size-4 accent-primary"
                    disabled={pickable.length === 0}
                    checked={picked > 0 && picked === pickable.length}
                    ref={(box) => {
                      if (box)
                        box.indeterminate =
                          picked > 0 && picked < pickable.length;
                    }}
                    onChange={(event) =>
                      toggle(pickable.map(keyOf), event.target.checked)
                    }
                  />
                </th>
                {!hideBot &&
                  head("bot", t("automations.bot"), "w-[13.4%] @max-5xl:w-44")}
                {head(
                  "when",
                  t("automations.when"),
                  cn(hideBot ? "w-[26%]" : "w-[20%]", "@max-5xl:w-57"),
                )}
                {head("job", t("automations.job"))}
                {head("state", t("automations.state"), "w-34 @max-5xl:w-28")}
                {head("next", t("automations.next"), cn("w-42", WIDE_ONLY))}
                <th className={cn("w-12", PINNED)}>
                  <span className="sr-only">{t("automations.edit")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {onPage.map((row) => {
                const key = keyOf(row);
                const { bot: name, when, job, next } = cell(row);
                const Kind = KIND_ICONS[startedBy(row)];
                const offered = acts(row);
                return (
                  <tr
                    key={key}
                    onClick={rowPress(() => open(row))}
                    onContextMenu={(event) => {
                      event.preventDefault();
                      setMenu(key);
                    }}
                    className={cn(
                      "relative h-10 cursor-pointer border-b bg-background last:border-b-0 @max-5xl:h-13",
                      chosen.has(key) ? CHOSEN : HOVER,
                    )}
                  >
                    <td className="px-3">
                      {row.automation && (
                        <input
                          type="checkbox"
                          aria-label={t("automations.selectOne", {
                            name: job.text,
                          })}
                          className="relative z-10 block size-4 accent-primary"
                          checked={chosen.has(key)}
                          onChange={(event) =>
                            toggle([key], event.target.checked)
                          }
                        />
                      )}
                    </td>
                    {!hideBot && (
                      <td className="px-3">
                        <span className="flex min-w-0 items-center gap-2 font-medium">
                          {row.bot && <HubAvatar id={row.bot} size={24} />}
                          <span className="truncate">{name}</span>
                        </span>
                      </td>
                    )}
                    <td className="px-3">
                      <button
                        type="button"
                        aria-label={t("automations.titleOf", {
                          name,
                          what: when,
                        })}
                        onClick={() => open(row)}
                        className="flex max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <Kind
                          aria-hidden
                          className="size-4 shrink-0 text-muted-foreground"
                        />
                        <span className="truncate">{when}</span>
                        {once(row) && <OnceBadge />}
                      </button>
                      {next.text && (
                        <span className="hidden truncate pl-6 text-xs text-muted-foreground @max-5xl:block">
                          {t("automations.next")}: {next.text}
                        </span>
                      )}
                    </td>
                    <td
                      className={cn(
                        "px-3 @5xl:truncate",
                        job.ours && "text-muted-foreground",
                      )}
                    >
                      <span className="@max-5xl:line-clamp-2">{job.text}</span>
                    </td>
                    <td className="px-3">
                      <StateMark state={row.state} />
                    </td>
                    <td className={cn("truncate px-3", WIDE_ONLY)}>
                      {next.text}
                    </td>
                    <td className={cn("px-2", PINNED)}>
                      {offered.length > 0 && (
                        <DropdownMenu
                          open={menu === key}
                          onOpenChange={(to) => setMenu(to ? key : undefined)}
                        >
                          <DropdownMenuTrigger asChild>
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t("automations.more", { name })}
                              className="relative z-10 text-muted-foreground"
                            >
                              <EllipsisIcon />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end">
                            {offered.map((one) => (
                              <DropdownMenuItem
                                key={one.label}
                                variant={
                                  one.destructive ? "destructive" : "default"
                                }
                                onSelect={one.act}
                              >
                                <one.icon aria-hidden />
                                {one.label}
                              </DropdownMenuItem>
                            ))}
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
