import { ChevronRightIcon, MoreHorizontalIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "../../ui/sheet";
import { FLAT_SHADE } from "../env/design";
import { ago, Face, useName, useT } from "../env/env";
import { wroteFor } from "../errand/wrote-for";
import { Shut } from "../page/shut";
import type { Version } from "../port/model";
import { historyRows } from "./rows";
import { VersionLines } from "./version-lines";

// What the history does to the page: each call is one change the app
// keeps through its port, after which it lists the versions again.
export interface HistoryActions {
  // Names the version made at `at`.
  name: (at: number, name: string) => void;
  // Brings the page back to the version made at `at`, with the pages
  // under it where `tree` is set; the restore is itself a new version.
  // Answers whether the port kept it: only then is it said to be done.
  restore: (at: number, options?: { tree?: boolean }) => Promise<boolean>;
  // Takes back what `who` changed since the version made at `since`.
  takeBack: (who: string, since: number) => Promise<boolean>;
  // Says what was done, in a line that goes away by itself.
  notify: (text: string) => void;
}

// The page's earlier states, newest first, each with who and when; one
// opened can be brought back, which is itself a new state.
export function History({
  open,
  close,
  closed,
  preview,
  versions: kept,
  hasChildren,
  readOnly = false,
  actions,
}: {
  // The page's versions as the port keeps them.
  versions: Version[];
  // Whether pages are inside it, which a version of it may take back
  // with it.
  hasChildren: boolean;
  // A reader sees the versions and changes none of them.
  readOnly?: boolean;
  actions: HistoryActions;
  open: boolean;
  close: () => void;
  // Where the focus goes once the sheet has closed.
  closed: () => void;
  preview: (v: Version | null) => void;
}) {
  const { t } = useT();
  const name = useName();
  // Newest first.
  const versions = [...kept].sort((x, y) => y.at - x.at);
  const rows = historyRows(versions);
  // The version shown, and the one it is compared with: the version
  // before it, or for a bot's task, the page before the task began.
  const [chosen, setChosen] = useState<{ v: Version; from?: Version } | null>(
    null,
  );
  const [unfolded, setUnfolded] = useState<Record<number, boolean>>({});
  const [naming, setNaming] = useState("");
  const firstRow = rows[0];
  const shown =
    chosen?.v ??
    (firstRow?.kind === "task" ? firstRow.items[0] : firstRow?.v) ??
    null;
  const shownFrom = chosen
    ? chosen.from
    : firstRow?.kind === "task"
      ? firstRow.start
      : undefined;
  const latest = shown === versions[0];
  // Who changed the page after the version shown, whose changes alone
  // can be taken back.
  const since = shown
    ? [
        ...new Set(
          versions.slice(0, versions.indexOf(shown)).flatMap((v) => v.authors),
        ),
      ]
    : [];
  useEffect(() => {
    preview(open && shown && !latest ? shown : null);
    return () => preview(null);
  }, [open, shown, latest, preview]);
  // An errand's bot is not among the app's people, and is named and
  // drawn as the version has it.
  const wrote = (id: string, of: Version[]) =>
    of.flatMap((v) => v.errands ?? []).find((e) => e.bot.id === id)?.bot;
  const author = (id: string, of: Version[]) => wrote(id, of)?.name || name(id);
  // A line for each bot that wrote these on an errand, once however
  // many of them it wrote.
  const onErrands = (of: Version[]) => [
    ...new Set(
      of
        .flatMap((v) => v.errands ?? [])
        .map((e) =>
          wroteFor(
            t,
            e.bot.name || name(e.bot.id),
            e.for.name || name(e.for.id),
          ),
        ),
    ),
  ];
  const errandLines = (of: Version[]) =>
    onErrands(of).map((line) => (
      <span
        key={line}
        className="block text-xs wrap-anywhere text-muted-foreground"
      >
        {line}
      </span>
    ));
  const versionLine = (
    v: Version,
    from: Version | undefined,
    nested = false,
  ) => (
    <button
      type="button"
      onClick={() => setChosen({ v, from })}
      className={cn(
        "flex min-h-9 w-full items-center gap-2 rounded px-2 py-1 text-left text-sm hover:bg-muted touch:min-h-11",
        nested && "pl-9",
        shown === v && "bg-muted",
      )}
    >
      <span className="flex -space-x-1">
        {v.authors.slice(0, 3).map((a) => (
          <Face
            key={a}
            id={a}
            called={author(a, [v])}
            bot={wrote(a, [v])?.bot}
            look={wrote(a, [v])?.look}
            size={18}
          />
        ))}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate">
          {v.tag ?? v.authors.map((a) => author(a, [v])).join(", ")}
        </span>
        {v.cause && !v.tag && !nested && (
          <span className="block truncate text-xs text-muted-foreground">
            {v.cause === "restore"
              ? t("history.restored")
              : t("history.for", { cause: v.cause })}
          </span>
        )}
        {!nested && errandLines([v])}
      </span>
      <span className="text-xs text-muted-foreground">{ago(t, v.at)}</span>
    </button>
  );
  const done = (text: string) => {
    setChosen(null);
    close();
    actions.notify(text);
  };
  return (
    <Sheet open={open} onOpenChange={(o) => !o && close()}>
      <SheetContent
        showCloseButton={false}
        overlayClassName={FLAT_SHADE}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          closed();
        }}
      >
        <Shut sheet />
        <SheetHeader>
          <SheetTitle>{t("history")}</SheetTitle>
          <SheetDescription className="sr-only">
            {t("history")}
          </SheetDescription>
        </SheetHeader>
        <div className="flex min-h-0 flex-1 flex-col gap-3 px-4 pb-4">
          {versions.length === 0 && (
            <p className="text-sm text-muted-foreground">{t("historyNone")}</p>
          )}
          <ul className="flex max-h-64 flex-col overflow-y-auto">
            {rows.map((row) => {
              if (row.kind === "one")
                return (
                  <li key={`v-${row.v.at}-${versions.indexOf(row.v)}`}>
                    {versionLine(row.v, versions[versions.indexOf(row.v) + 1])}
                  </li>
                );
              // A bot's task is one line: who, what it was asked and
              // when. Unfolded, its versions show under it.
              const key = row.start?.at ?? row.items.at(-1)!.at;
              const open = !!unfolded[key];
              const end = row.items[0];
              const working = end.task !== "end";
              return (
                <li key={`task-${key}`}>
                  <div
                    className={cn(
                      "flex min-h-9 items-center rounded hover:bg-muted touch:min-h-11",
                      shown === end && !chosen?.from && "bg-muted",
                      chosen?.v === end &&
                        chosen.from === row.start &&
                        "bg-muted",
                    )}
                  >
                    <button
                      type="button"
                      aria-expanded={open}
                      aria-label={t(open ? "history.fold" : "history.unfold")}
                      onClick={() =>
                        setUnfolded((u) => ({ ...u, [key]: !open }))
                      }
                      className="flex size-7 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-background/60 touch:size-11"
                    >
                      <ChevronRightIcon
                        className={cn(
                          "size-3.5 transition-transform duration-100",
                          open && "rotate-90",
                        )}
                      />
                    </button>
                    <button
                      type="button"
                      onClick={() => setChosen({ v: end, from: row.start })}
                      className="flex min-w-0 flex-1 items-center gap-2 self-stretch py-1 pr-2 text-left text-sm"
                    >
                      <Face
                        id={row.who}
                        called={author(row.who, row.items)}
                        bot={wrote(row.who, row.items)?.bot}
                        look={wrote(row.who, row.items)?.look}
                        size={18}
                      />
                      <span className="min-w-0 flex-1">
                        <span className="flex min-w-0 gap-2">
                          <span className="min-w-0 truncate">
                            {author(row.who, row.items)}
                          </span>
                          <span className="min-w-0 truncate text-muted-foreground">
                            {row.cause}
                          </span>
                          {working && (
                            <span className="shrink-0 text-muted-foreground">
                              {t("history.working")}
                            </span>
                          )}
                        </span>
                        {errandLines(row.items)}
                      </span>
                      <span className="text-xs text-muted-foreground">
                        {ago(t, end.at)}
                      </span>
                    </button>
                  </div>
                  {open && (
                    <ul>
                      {row.items.map((v, i) => (
                        <li key={`${v.at}-${i}`}>
                          {versionLine(
                            v,
                            versions[versions.indexOf(v) + 1],
                            true,
                          )}
                        </li>
                      ))}
                    </ul>
                  )}
                </li>
              );
            })}
          </ul>
          {shown && (
            <>
              <div className="min-h-0 flex-1 overflow-y-auto rounded-md bg-muted/40 p-3 text-sm whitespace-pre-wrap">
                <p className="mb-2 font-semibold">
                  {shown.title || t("untitled")}
                </p>
                <VersionLines
                  now={shown}
                  before={shownFrom ?? versions[versions.indexOf(shown) + 1]}
                />
              </div>
              {/* What the colours mean, each word in its own colour. */}
              <p className="flex gap-1.5 text-xs text-muted-foreground">
                <span className="rounded bg-emerald-500/15 px-1">
                  {t("history.new")}
                </span>
                <span className="rounded bg-amber-500/15 px-1">
                  {t("history.changed")}
                </span>
                <span className="rounded bg-red-500/10 px-1 line-through">
                  {t("history.gone")}
                </span>
              </p>
              {readOnly ? null : latest ? (
                <form
                  className="flex gap-2"
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!naming.trim()) return;
                    actions.name(shown.at, naming.trim());
                    setNaming("");
                  }}
                >
                  <input
                    value={naming}
                    onChange={(e) => setNaming(e.target.value)}
                    placeholder={t("history.namePlaceholder")}
                    aria-label={t("history.name")}
                    className="h-9 min-w-0 flex-1 rounded-md border bg-transparent px-2 text-sm"
                  />
                  <Button type="submit" variant="secondary">
                    {t("history.name")}
                  </Button>
                </form>
              ) : (
                <div className="flex flex-col gap-2">
                  <Button
                    onClick={async () => {
                      if (await actions.restore(shown.at))
                        done(t("history.restoredToast"));
                    }}
                  >
                    {t("restoreVersion")}
                  </Button>
                  {(hasChildren || since.length > 0) && (
                    <DropdownMenu>
                      <DropdownMenuTrigger
                        aria-label={t("more")}
                        className="flex h-9 items-center justify-center gap-1.5 rounded-md text-sm text-muted-foreground hover:bg-muted touch:h-11"
                      >
                        <MoreHorizontalIcon className="size-4" />
                        {t("more")}
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="start" className="w-auto">
                        {hasChildren && (
                          <DropdownMenuItem
                            onSelect={async () => {
                              if (
                                await actions.restore(shown.at, { tree: true })
                              )
                                done(t("history.restoredToast"));
                            }}
                          >
                            {t("history.restoreTree")}
                          </DropdownMenuItem>
                        )}
                        {since.map((who) => (
                          <DropdownMenuItem
                            key={who}
                            onSelect={async () => {
                              if (await actions.takeBack(who, shown.at))
                                done(
                                  t("history.revertedToast", {
                                    who: author(who, versions),
                                  }),
                                );
                            }}
                          >
                            {t("history.revertAuthor", {
                              who: author(who, versions),
                            })}
                          </DropdownMenuItem>
                        ))}
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </div>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
