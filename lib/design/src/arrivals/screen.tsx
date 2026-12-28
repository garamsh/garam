import { useRef, useState } from "react";

import { InboxHeading } from "../components/inbox";
import { EmptyPane } from "../components/empty-pane";
import { Rows } from "../components/rows-loading";
import { OrgFilter, OrgUnread } from "../inbox/org-filter";
import { InboxChoose } from "../inbox/reading";
import { useEnv } from "./env";
import type { InboxPort } from "./port";
import { type Group, groupsOf, sectionsOf, settled } from "./group";
import { InboxLines } from "./list";
import { InboxPane } from "./pane";
import { type Lists, useInbox } from "./use-inbox";

/**
 * The Inbox (ADR-0475 decision 9): one list of what came, and beside it
 * the one opened. What came does not change, and each is answered once.
 */
export function InboxScreen({ port }: { port: InboxPort }) {
  const { t, why, menu, open } = useEnv();
  const [org, setOrg] = useState<string>();
  const { lists, failed, reload, more } = useInbox(port, org);
  const [showDone, setShowDone] = useState(false);
  // The line last opened, as it stood then: it stays open where a read
  // no longer lists it.
  const [held, setHeld] = useState<Group>();
  // Marked here before garam says so.
  const [seen, setSeen] = useState<ReadonlySet<string>>(new Set());
  const list = useRef<HTMLDivElement>(null);

  const shown = lists && readOf(lists, seen);
  const current =
    held &&
    ([...(shown?.open ?? []), ...(shown?.done ?? [])].find(
      (group) => group.key === held.key,
    ) ??
      held);

  const select = (group: Group) => {
    setHeld(group);
    const unread = group.rows.filter((row) => !row.read).map((row) => row.id);
    if (unread.length === 0) return;
    setSeen((before) => new Set([...before, ...unread]));
    // A mark that did not take shows again with the next read.
    port.markRead(unread).catch(() =>
      setSeen((before) => {
        const after = new Set(before);
        for (const id of unread) after.delete(id);
        return after;
      }),
    );
  };

  // Escape closes what is open and goes back to its line.
  const close = () => {
    const key = held?.key;
    setHeld(undefined);
    [...(list.current?.querySelectorAll<HTMLElement>("[data-row]") ?? [])]
      .find((line) => line.dataset.row === key)
      ?.focus();
  };

  return (
    <div
      className="@container flex min-h-0 min-w-0 flex-1"
      onKeyDown={(event) => {
        if (event.key === "Escape" && held && !event.defaultPrevented) close();
      }}
    >
      <section
        aria-label={t("arrivals.title")}
        className="flex w-80 shrink-0 flex-col border-r @4xl:w-105"
      >
        <div className="px-2">
          <InboxHeading title={t("arrivals.title")} lead={menu} />
          {lists && (
            <div className="px-3 pb-1 empty:hidden">
              <OrgFilter
                orgs={lists.open.orgs}
                total={lists.open.yours}
                only={org}
                choose={(next) => {
                  setOrg(next);
                  setHeld(undefined);
                }}
                words={{
                  label: t("arrivals.orgFilter"),
                  all: t("arrivals.orgAll"),
                  allShort: t("arrivals.orgAllShort"),
                }}
              />
            </div>
          )}
        </div>
        <div ref={list} className="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
          {lists?.open.unread.map((one) => (
            <OrgUnread
              key={one.id}
              line={t(
                one.why === "old" ? "arrivals.orgOld" : "arrivals.orgFailed",
                { name: one.name },
              )}
              retry={t("arrivals.retry")}
              onRetry={() => void reload()}
            />
          ))}
          {failed && lists && (
            <OrgUnread
              line={why(failed.error)}
              retry={t("arrivals.retry")}
              onRetry={() => void reload()}
            />
          )}
          {!lists && !failed && <Rows label={t("arrivals.loading")} rows={4} />}
          {!lists && failed && (
            <EmptyPane
              line={t("arrivals.failed")}
              about={why(failed.error)}
              action={{
                label: t("arrivals.retry"),
                run: () => void reload(),
              }}
            />
          )}
          {lists && shown && (
            <InboxLines
              sections={sectionsOf({ ...lists.open, rows: shown.openRows })}
              current={current?.key}
              select={select}
              openWorking={(task) =>
                open({
                  id: task.link,
                  space: task.space,
                  at: task.at,
                  kind: "task",
                  link: task.link,
                  what: "take",
                  title: task.title,
                  turn: false,
                  reply: "none",
                  preview: "read",
                  opens: "task",
                  read: true,
                  done: false,
                })
              }
              more={lists.open.more ? () => more("open") : undefined}
              done={{
                open: showDone,
                toggle: () => setShowDone((was) => !was),
                groups: shown.done,
                count: lists.done.more ? undefined : shown.done.length,
                more: lists.done.more ? () => more("done") : undefined,
              }}
            />
          )}
        </div>
      </section>
      <main className="flex min-h-0 min-w-0 flex-1 flex-col">
        {current ? (
          <InboxPane
            key={current.key}
            group={current}
            port={port}
            answered={() => void reload()}
          />
        ) : (
          <InboxChoose line={t("arrivals.choose")} />
        )}
      </main>
    </div>
  );
}

// The rows as they are shown: those put away, and those a question of
// ended, under "done", and the marks made here taken up.
function readOf(lists: Lists, seen: ReadonlySet<string>) {
  const marked = (rows: Lists["open"]["rows"]) =>
    rows.map((row) => (seen.has(row.id) ? { ...row, read: true } : row));
  const openRows = marked(lists.open.rows);
  const ended = openRows.filter(settled);
  return {
    openRows,
    open: groupsOf(openRows.filter((row) => !settled(row))),
    done: groupsOf([...ended, ...marked(lists.done.rows)]),
  };
}
