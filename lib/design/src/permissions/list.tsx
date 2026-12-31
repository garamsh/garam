import {
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  ChevronUpIcon,
  ListFilterIcon,
  PlusIcon,
  SearchIcon,
  TriangleAlertIcon,
  XIcon,
} from "lucide-react";
import { Fragment, useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import { edited } from "../cowork/home/edited";
import { useIsMobile } from "../hooks/use-mobile";
import { cn } from "../lib/class-names";
import { intlLocale } from "../lib/locale";
import { rowPress } from "../lib/row-press";
import { useRead } from "../skills/env";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { cellsOf } from "./cells";
import { EffectMark } from "./effect";
import { useEnv } from "./env";
import { PermissionsHead, type Tab } from "./head";
import type { PermissionsPort, Rule } from "./port";
import type { Word } from "./words";

const PAGE = 50;

const ORIGINS: Record<string, Word> = {
  "": "rules.origin.manual",
  documents: "rules.origin.documents",
  members: "rules.origin.members",
  bots: "rules.origin.bots",
  clusters: "rules.origin.clusters",
};

function originWord(origin: string | undefined): Word {
  return ORIGINS[origin ?? ""] ?? "rules.origin.auto";
}

type Column =
  "name" | "effect" | "who" | "may" | "where" | "origin" | "changed";

// The choices of one filter, the first of which lifts it.
function Choices({
  value,
  options,
  onChange,
}: {
  value: string;
  options: [string, string][];
  onChange: (value: string) => void;
}) {
  const { t } = useEnv();
  return (
    <DropdownMenuRadioGroup value={value} onValueChange={onChange}>
      <DropdownMenuRadioItem value="">
        {t("rules.filter.any")}
      </DropdownMenuRadioItem>
      {options.map(([option, word]) => (
        <DropdownMenuRadioItem key={option} value={option}>
          {word}
        </DropdownMenuRadioItem>
      ))}
    </DropdownMenuRadioGroup>
  );
}

// One of the filters over the list, which says what is chosen.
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
  const chosen = options.find(([option]) => option === value)?.[1];
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="lg"
          className={cn(
            "max-md:hidden",
            chosen && "border-foreground font-semibold",
          )}
        >
          {chosen ?? label}
          <ChevronDownIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        <Choices value={value} options={options} onChange={onChange} />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// The organization's permission rules.
export function RuleList({
  port,
  org,
  onTab,
  show,
  create,
}: {
  port: PermissionsPort;
  org: string;
  onTab: (tab: Tab) => void;
  // Opens one rule's page.
  show: (rule: string) => void;
  create: () => void;
}) {
  const env = useEnv();
  const { t, why, locale } = env;
  const load = useCallback(() => port.rules(org), [port, org]);
  const phone = useIsMobile();
  const read = useRead(load, undefined, {
    org,
    screen: "permissions",
    id: "rules",
  });
  const [search, setSearch] = useState("");
  const [origin, setOrigin] = useState("");
  const [effect, setEffect] = useState("");
  const [state, setState] = useState("");
  // Unchosen, the list stands with what changed last on top, and by name
  // where the app is not told when.
  const [sorted, setSort] = useState<{ by: Column; down: boolean }>();
  const [page, setPage] = useState(0);
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [partial, setPartial] = useState<{
    total: number;
    left: Rule[];
  }>();

  const rules = read.data?.items;
  const told = !!rules?.some((rule) => rule.says);
  const cells = new Map(
    rules?.map((rule) => [rule.id, cellsOf(env, read.data?.names, rule)]),
  );
  const cell = (rule: Rule) => cells.get(rule.id)!;
  const dated = !!rules?.some((rule) => rule.changed);
  const sort = sorted ?? {
    by: dated ? "changed" : "name",
    down: dated,
  };
  const now = new Date();
  const when = (at: string) =>
    edited(at, now, intlLocale(locale), t("rules.changed.now"));
  const word = (rule: Rule, by: Column) =>
    by === "changed"
      ? // An ISO time sorts as it reads.
        (rule.changed?.at ?? "")
      : by === "name"
        ? rule.name
        : by === "who" || by === "may" || by === "where"
          ? cell(rule)[by]
          : by === "effect"
            ? t(rule.effect === "allow" ? "rules.allow" : "rules.block")
            : t(originWord(rule.origin));
  const needle = search.trim().toLowerCase();
  const shown = (rules ?? [])
    .filter(
      (rule) =>
        [rule.name, ...cell(rule).searched].some((said) =>
          said.toLowerCase().includes(needle),
        ) &&
        (origin === "" || originWord(rule.origin) === origin) &&
        (effect === "" || rule.effect === effect) &&
        (state === "" || (rule.draft ? "draft" : "active") === state),
    )
    .sort(
      (a, b) =>
        word(a, sort.by).localeCompare(word(b, sort.by)) * (sort.down ? -1 : 1),
    );
  const pages = Math.max(1, Math.ceil(shown.length / PAGE));
  const at = Math.min(page, pages - 1);
  const rows = shown.slice(at * PAGE, (at + 1) * PAGE);
  // A rule a filter hides is not deleted with the rest.
  const selected = shown.filter((rule) => chosen.has(rule.id));
  const pickable = rows.filter((rule) => rule.removable);
  const picked = pickable.filter((rule) => chosen.has(rule.id)).length;
  const filtered = needle !== "" || origin || effect || state;

  const narrow = (set: (value: string) => void) => (value: string) => {
    set(value);
    setPage(0);
  };
  const filters = [
    {
      label: t("rules.filter.origin"),
      value: origin,
      options: [...new Set((rules ?? []).map((r) => originWord(r.origin)))].map(
        (key): [string, string] => [key, t(key)],
      ),
      onChange: narrow(setOrigin),
    },
    {
      label: t("rules.filter.effect"),
      value: effect,
      options: [
        ["allow", t("rules.allow")],
        ["block", t("rules.block")],
      ] as [string, string][],
      onChange: narrow(setEffect),
    },
    {
      label: t("rules.filter.state"),
      value: state,
      options: [
        ["active", t("rules.active")],
        ["draft", t("rules.draft")],
      ] as [string, string][],
      onChange: narrow(setState),
    },
  ];
  const toggle = (ids: string[], on: boolean) =>
    setChosen((was) => {
      const next = new Set(was);
      for (const id of ids) {
        if (on) next.add(id);
        else next.delete(id);
      }
      return next;
    });

  // One at a time, so what could not be deleted is known by name.
  async function remove(targets: Rule[]) {
    setAsking(false);
    setBusy(true);
    setPartial(undefined);
    const left: Rule[] = [];
    for (const rule of targets) {
      try {
        await port.remove(org, rule.id);
        toggle([rule.id], false);
      } catch {
        left.push(rule);
      }
    }
    setBusy(false);
    if (left.length > 0) setPartial({ total: targets.length, left });
    read.reload();
  }

  const pager = (
    <div className="ml-auto flex items-center gap-1 self-end text-sm text-muted-foreground">
      <span>
        {t("rules.range", {
          from: String(shown.length === 0 ? 0 : at * PAGE + 1),
          to: String(at * PAGE + rows.length),
          total: String(shown.length),
        })}
      </span>
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("rules.previous")}
        disabled={at === 0}
        onClick={() => setPage(at - 1)}
      >
        <ChevronLeftIcon />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("rules.next")}
        disabled={at >= pages - 1}
        onClick={() => setPage(at + 1)}
      >
        <ChevronRightIcon />
      </Button>
    </div>
  );

  const head = (column: Column, label: Word, className?: string) => {
    const Icon =
      sort.by !== column
        ? ChevronsUpDownIcon
        : sort.down
          ? ChevronDownIcon
          : ChevronUpIcon;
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
            "inline-flex min-h-6 cursor-pointer items-center gap-1 outline-none focus-visible:ring-2 focus-visible:ring-ring",
            sort.by === column && "font-semibold text-foreground",
          )}
        >
          {t(label)}
          <Icon aria-hidden className="size-3.5" />
        </button>
      </th>
    );
  };

  return (
    <section aria-label={t("rules.title")} className="flex flex-col gap-4">
      <PermissionsHead
        tab="rules"
        onTab={onTab}
        count={rules?.length}
        action={
          <>
            {selected.length > 0 && (
              <>
                <span className="text-sm text-muted-foreground">
                  {t("rules.selected", { count: String(selected.length) })}
                </span>
                <Button
                  variant="outline"
                  size="lg"
                  disabled={busy}
                  onClick={() => setAsking(true)}
                >
                  {t("rules.delete")}
                </Button>
              </>
            )}
            {read.data?.mayCreate && (
              <Button
                size="lg"
                className="px-3.5 max-md:size-9 max-md:px-0"
                aria-label={t("rules.new")}
                onClick={create}
              >
                <PlusIcon aria-hidden className="md:hidden" />
                <span className="max-md:hidden">{t("rules.new")}</span>
              </Button>
            )}
          </>
        }
      />
      {partial && (
        <div
          role="alert"
          className="flex flex-wrap items-center gap-3 rounded-xl border border-danger/50 bg-danger/8 px-4 py-2 text-sm"
        >
          <TriangleAlertIcon
            aria-hidden
            className="size-4 shrink-0 text-danger"
          />
          <p className="min-w-0 flex-1 wrap-anywhere">
            {t("rules.delete.partial", {
              total: String(partial.total),
              done: String(partial.total - partial.left.length),
              names: partial.left.map((rule) => rule.name).join(", "),
            })}
          </p>
          <Button variant="outline" onClick={() => remove(partial.left)}>
            {t("rules.retry")}
          </Button>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("rules.delete.dismiss")}
            onClick={() => setPartial(undefined)}
          >
            <XIcon />
          </Button>
        </div>
      )}
      {read.failure !== undefined && (
        <div className="flex items-center gap-2">
          <p role="alert" className="text-sm text-danger">
            {t("rules.failed", { reason: why(read.failure) })}
          </p>
          <Button variant="outline" onClick={read.reload}>
            {t("rules.retry")}
          </Button>
        </div>
      )}
      {!rules ? (
        read.failure === undefined && <Rows label={t("rules.title")} />
      ) : rules.length === 0 ? (
        <p className="rounded-xl border bg-card px-4 py-5 text-sm text-muted-foreground">
          {t("rules.none")}
        </p>
      ) : (
        <>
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
                aria-label={t("rules.search")}
                placeholder={t(phone ? "rules.find" : "rules.search")}
                className="h-9 pl-9 max-md:h-11"
              />
            </div>
            {filters.map((filter) => (
              <Filter key={filter.label} {...filter} />
            ))}
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="outline"
                  size="icon-lg"
                  aria-label={t("rules.filter")}
                  className={cn(
                    "size-11 md:hidden",
                    (origin || effect || state) && "border-foreground",
                  )}
                >
                  <ListFilterIcon />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {filters.map(({ label, ...filter }) => (
                  <Fragment key={label}>
                    <DropdownMenuLabel>{label}</DropdownMenuLabel>
                    <Choices {...filter} />
                  </Fragment>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
            {filtered && (
              <Button
                variant="link"
                onClick={() => {
                  setSearch("");
                  setOrigin("");
                  setEffect("");
                  setState("");
                  setPage(0);
                }}
              >
                {t("rules.filter.clear")}
              </Button>
            )}
            {!phone && pager}
          </div>
          {shown.length === 0 ? (
            <p className="px-3 py-5 text-sm text-muted-foreground">
              {t("rules.noMatch")}
            </p>
          ) : (
            // Columns are left out by the table's own width, which a side
            // bar takes from the screen's, so the names keep a column.
            <div className="@container">
              <table className="w-full table-fixed border-y text-sm">
                <thead className="bg-muted/40 text-muted-foreground max-md:hidden">
                  <tr className="h-9 border-b">
                    <th className="w-11 px-3 text-left">
                      <input
                        type="checkbox"
                        aria-label={t("rules.selectAll")}
                        className="block size-4 accent-primary"
                        disabled={pickable.length === 0}
                        checked={picked > 0 && picked === pickable.length}
                        ref={(box) => {
                          if (box) {
                            box.indeterminate =
                              picked > 0 && picked < pickable.length;
                          }
                        }}
                        onChange={(event) =>
                          toggle(
                            pickable.map((rule) => rule.id),
                            event.target.checked,
                          )
                        }
                      />
                    </th>
                    {head("name", "rules.col.name")}
                    {head(
                      "effect",
                      "rules.col.effect",
                      told ? "w-22.5" : "w-32",
                    )}
                    {told && (
                      <>
                        {head("who", "rules.who", "w-[14.75%]")}
                        {head(
                          "may",
                          "rules.col.may",
                          "w-[20.5%] @max-4xl:hidden",
                        )}
                        {head(
                          "where",
                          "rules.where",
                          "w-[15.5%] @max-5xl:hidden",
                        )}
                      </>
                    )}
                    {head(
                      "origin",
                      "rules.col.origin",
                      told ? "w-30 @max-7xl:hidden" : "w-48",
                    )}
                    {dated &&
                      head(
                        "changed",
                        "rules.col.changed",
                        "w-48 @max-[88rem]:w-32",
                      )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((rule) => (
                    <tr
                      key={rule.id}
                      onClick={rowPress(() => show(rule.id))}
                      className={cn(
                        "relative h-10 cursor-pointer border-b last:border-b-0 max-md:flex max-md:h-auto max-md:flex-wrap max-md:items-center max-md:gap-x-2 max-md:py-2.5",
                        chosen.has(rule.id) && "bg-primary/5",
                      )}
                    >
                      <td className="px-3 max-md:hidden">
                        {rule.removable && (
                          <input
                            type="checkbox"
                            aria-label={t("rules.select", { name: rule.name })}
                            className="relative z-10 block size-4 accent-primary"
                            checked={chosen.has(rule.id)}
                            onChange={(event) =>
                              toggle([rule.id], event.target.checked)
                            }
                          />
                        )}
                      </td>
                      <td
                        className={cn(
                          "px-3 max-md:w-full max-md:px-0",
                          dated && "max-md:pr-20",
                        )}
                      >
                        <span className="flex items-center gap-2">
                          <button
                            type="button"
                            onClick={() => show(rule.id)}
                            className="min-w-0 cursor-pointer truncate rounded-sm text-left font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring"
                          >
                            {rule.name}
                          </button>
                          {rule.draft && (
                            <Badge
                              variant="outline"
                              className={cn(told && "max-md:hidden")}
                            >
                              {t("rules.draft")}
                            </Badge>
                          )}
                        </span>
                      </td>
                      <td className="px-3 max-md:px-0">
                        <EffectMark effect={rule.effect} />
                      </td>
                      {told && (
                        <>
                          <td
                            className={cn(
                              "truncate px-3 max-md:min-w-0 max-md:px-0 max-md:text-muted-foreground",
                              rule.says?.kind === "code" &&
                                "text-muted-foreground",
                            )}
                          >
                            {cell(rule).who}
                          </td>
                          <td className="truncate px-3 @max-4xl:hidden">
                            {cell(rule).may}
                          </td>
                          <td className="truncate px-3 @max-5xl:hidden">
                            {cell(rule).where}
                          </td>
                          {rule.draft && (
                            <td className="hidden max-md:block">
                              <Badge variant="outline">
                                {t("rules.draft")}
                              </Badge>
                            </td>
                          )}
                        </>
                      )}
                      <td
                        className={cn(
                          "truncate px-3 text-muted-foreground max-md:px-0",
                          told && "@max-7xl:hidden",
                        )}
                      >
                        {t(originWord(rule.origin))}
                      </td>
                      {dated && (
                        <td className="truncate px-3 text-muted-foreground max-md:absolute max-md:top-2.5 max-md:right-0 max-md:px-0">
                          {rule.changed && when(rule.changed.at)}
                          {rule.changed?.by && (
                            <span className="max-md:hidden @max-[88rem]:hidden">
                              , {rule.changed.by}
                            </span>
                          )}
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {phone && pager}
        </>
      )}
      <AlertDialog open={asking} onOpenChange={setAsking}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("rules.delete.title", { count: String(selected.length) })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("rules.delete.body")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("rules.delete.cancel")}</AlertDialogCancel>
            <Button variant="destructive" onClick={() => remove(selected)}>
              {t("rules.delete")}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}
