import { useRef, useState } from "react";

import { InboxHeading } from "../components/inbox";
import { EmptyPane } from "../components/empty-pane";
import { Rows } from "../components/rows-loading";
import { ScreenHead } from "../components/screen-head";
import { useRetryAfter } from "../hooks/use-retry-after";
import { OrgFilter, OrgUnread } from "../inbox/org-filter";
import { InboxChoose } from "../inbox/reading";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import type { InboxRow } from "./model";
import type { Answering, InboxPort, Marks } from "./port";
import {
  doneOf,
  type Group,
  groupsOf,
  type Holding,
  sectionsOf,
  settled,
  unseen,
} from "./group";
import { InboxLines } from "./list";
import { NewMessage } from "./new-message";
import { InboxPane } from "./pane";
import { type Lists, useInbox } from "./use-inbox";
import { useSpam } from "./use-spam";

const UNREAD = {
  failed: "arrivals.orgFailed",
  old: "arrivals.orgOld",
  moving: "arrivals.orgMoving",
} as const;

/**
 * The Inbox (ADR-0475 decision 9): one list of what came, and beside it
 * the one opened. What came does not change, and each is answered once.
 */
export function InboxScreen({ port }: { port: InboxPort }) {
  const { t, why, menu, open } = useEnv();
  const [org, setOrg] = useState<string>();
  const { lists, failed, reload, more } = useInbox(port, org);
  useRetryAfter(lists?.open.unread, reload);
  const spam = useSpam(port, !!lists || !!failed);
  const [showSpam, setShowSpam] = useState(false);
  const [showDone, setShowDone] = useState(false);
  const [writing, setWriting] = useState(false);
  // The line last opened, as it stood then: it stays open where a read
  // no longer lists it.
  const [held, setHeld] = useState<Group>();
  // What of it ended unseen: it stays among the news while it is open.
  const [holding, setHolding] = useState<Holding>(new Set<string>());
  // Marked here before garam says so.
  const [marked, setMarked] = useState<readonly Marked[]>([]);
  const [unmarked, setUnmarked] = useState<{
    error: unknown;
    again: () => void;
  }>();
  const list = useRef<HTMLDivElement>(null);

  const shown = lists && readOf(lists, marked, holding);
  const spamGroups = groupsOf(
    org ? spam.rows.filter((row) => row.space?.id === org) : spam.rows,
  );
  const partial = !!failed || !!lists?.open.unread.length;
  const current =
    held &&
    ([...(shown?.open ?? []), ...(shown?.done ?? [])].find(
      (group) => group.key === held.key,
    ) ??
      held);

  // Draws the marks at once. A row put away or off is then read again,
  // and drawn as garam says; a mark that did not take is undrawn and
  // said.
  const mark = (rows: readonly InboxRow[], marks: Marks) => {
    const ids = rows.map((row) => row.id);
    const mine = { ids: new Set(ids), marks };
    const drop = () =>
      setMarked((before) => before.filter((one) => one !== mine));
    setMarked((before) => [...before, mine]);
    setUnmarked(undefined);
    port.mark(ids, marks).then(
      async () => {
        if (marks.done === undefined && marks.later === undefined) return;
        if (await reload()) drop();
      },
      (error: unknown) => {
        drop();
        setUnmarked({ error, again: () => mark(rows, marks) });
      },
    );
  };

  const select = (group: Group) => {
    setHeld(group);
    setHolding(new Set(group.rows.filter(unseen).map((row) => row.id)));
    const unread = group.rows.filter((row) => !row.read);
    if (unread.length > 0) mark(unread, { read: true });
  };

  // What answers a line answers for every row of it, so all are put
  // away. A further open question of the link is a line of its own.
  const answering = (group: Group): Answering => {
    const after = async (sent: Promise<void>) => {
      await sent;
      // The answer went through; a row left behind can be put away by
      // hand.
      if (group.rows.length > 1)
        await port
          .mark(
            group.rows.map((row) => row.id),
            { done: true, read: true },
          )
          .catch(() => {});
    };
    return {
      answer: (row, answer) => after(port.answer(row, answer)),
      reply: (row, words, requestId) =>
        after(port.reply(row, words, requestId)),
      finish: (row) => after(port.finish(row)),
    };
  };

  // Escape closes what is open and goes back to its line.
  const close = () => {
    const key = held?.key;
    setHeld(undefined);
    setHolding(new Set());
    [...(list.current?.querySelectorAll<HTMLElement>("[data-row]") ?? [])]
      .find((line) => line.dataset.row === key)
      ?.focus();
  };

  const write = port.compose && (
    <Button
      variant="outline"
      className="h-9 rounded-row px-3.5 text-sm"
      onClick={() => setWriting(true)}
    >
      {t("arrivals.new")}
    </Button>
  );
  // Beside either layout, so that it stays open as one gives way to the
  // other.
  const message = writing && port.compose && (
    <NewMessage compose={port.compose} close={() => setWriting(false)} />
  );
  // With nothing to list the screen is one line and what writes a
  // message, and no second pane (ADR-0430).
  const bare =
    !!shown &&
    !org &&
    !current &&
    !failed &&
    !unmarked &&
    lists.open.unread.length === 0 &&
    lists.open.mine.length === 0 &&
    !lists.open.more &&
    !lists.done.more &&
    shown.open.length === 0 &&
    shown.done.length === 0 &&
    spamGroups.length === 0;
  return (
    <>
      {bare ? (
        <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto px-10 pt-7 max-md:px-4 max-md:pt-0">
          <ScreenHead title={t("arrivals.title")} lead={menu} />
          <div className="flex flex-1 flex-col items-center justify-center gap-4 pb-16">
            <p role="note" className="text-lg font-semibold">
              {t("arrivals.empty")}
            </p>
            {write}
          </div>
        </div>
      ) : (
        <div
          className="@container flex min-h-0 min-w-0 flex-1"
          onKeyDown={(event) => {
            if (event.key === "Escape" && held && !event.defaultPrevented)
              close();
          }}
        >
          <section
            aria-label={t("arrivals.title")}
            className="flex w-80 shrink-0 flex-col border-r @4xl:w-105"
          >
            <div className="px-2">
              <InboxHeading title={t("arrivals.title")} lead={menu}>
                {/* Not before the read: the button may move then. */}
                {(lists || failed) && write}
              </InboxHeading>
              {lists && (
                <div className="px-3 pb-1 empty:hidden">
                  <OrgFilter
                    orgs={lists.open.orgs}
                    total={lists.open.yours}
                    only={org}
                    choose={(next) => {
                      setOrg(next);
                      setHeld(undefined);
                      setHolding(new Set());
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
            <div
              ref={list}
              className="min-h-0 flex-1 overflow-y-auto px-2 pb-2"
            >
              {lists?.open.unread.map((one) => (
                <OrgUnread
                  key={one.id}
                  line={t(UNREAD[one.why], { name: one.name })}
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
              {unmarked && (
                <OrgUnread
                  line={why(unmarked.error)}
                  retry={t("arrivals.retry")}
                  onRetry={unmarked.again}
                />
              )}
              {!lists && !failed && (
                <Rows label={t("arrivals.loading")} rows={4} />
              )}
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
                  sections={sectionsOf(
                    { ...lists.open, rows: shown.openRows },
                    holding,
                  )}
                  // One organization's lines are counted as listed.
                  count={org ? undefined : lists.open.yours}
                  current={current?.key}
                  select={select}
                  mark={mark}
                  openTask={(task) =>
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
                  partial={partial}
                  spam={{
                    open: showSpam,
                    toggle: () => setShowSpam((was) => !was),
                    groups: spamGroups,
                  }}
                  more={lists.open.more ? () => more("open") : undefined}
                  done={{
                    open: showDone,
                    toggle: () => setShowDone((was) => !was),
                    groups: shown.done,
                    count:
                      lists.done.more || partial
                        ? undefined
                        : shown.done.length,
                    more: lists.done.more ? () => more("done") : undefined,
                  }}
                />
              )}
            </div>
          </section>
          {/* The app's frame holds the page's main landmark. */}
          <section
            aria-label={t("arrivals.opened")}
            className="flex min-h-0 min-w-0 flex-1 flex-col"
          >
            {current ? (
              <InboxPane
                key={current.key}
                group={current}
                port={port}
                answering={answering(current)}
                answered={() => {
                  void reload();
                  void spam.reload();
                }}
              />
            ) : (
              <InboxChoose line={t("arrivals.choose")} />
            )}
          </section>
        </div>
      )}
      {message}
    </>
  );
}

interface Marked {
  ids: ReadonlySet<string>;
  marks: Marks;
}

// The rows as they are shown: those put away, and those a question of
// ended and the reader saw, under "done", with the marks made here
// taken up.
function readOf(lists: Lists, marked: readonly Marked[], holding: Holding) {
  const rows = [...lists.open.rows, ...lists.done.rows].map((row) =>
    marked.reduce(
      (as, one) => (one.ids.has(row.id) ? { ...as, ...one.marks } : as),
      { ...row },
    ),
  );
  const openRows = rows.filter((row) => !row.done);
  return {
    openRows,
    open: groupsOf(openRows.filter((row) => !settled(row, holding))),
    done: groupsOf(doneOf({ rows, mine: lists.open.mine }, holding)),
  };
}
