import type { KeyboardEvent, MouseEvent, ReactNode } from "react";

import {
  inboxDone,
  InboxDoneLabel,
  InboxGroupHeading,
  InboxRule,
} from "../components/inbox";
import { StageGlyph } from "../inbox/stage-glyph";
import { InboxListRow, type RowAction } from "../inbox/row";
import { orgColor } from "../lib/org-color";
import { openMore } from "../teams/context-menu";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import { Face } from "./face";
import type { InboxRow, OwnTask } from "./model";
import { senderOf, titleOf, whyOf } from "./words-of";
import { Affiliation, SpaceBadge } from "./badge";
import { type Group, headOf, open, putOff, type Sections } from "./group";
import { marksOf } from "./marks";
import type { Marks } from "./port";

// A line of this list is 62px.
const tall = "min-h-15.5";

// Up and Down move between the lines, Home and End to the first and the
// last; Enter is the line's own.
function walk(event: KeyboardEvent<HTMLDivElement>) {
  const lines = [
    ...event.currentTarget.querySelectorAll<HTMLElement>("[data-row]"),
  ];
  const at = lines.indexOf(event.target as HTMLElement);
  if (at < 0) return;
  // The menu a right click opens, by its keys.
  if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) {
    openMore(
      {
        currentTarget: lines[at],
        preventDefault: () => event.preventDefault(),
      } as unknown as MouseEvent<HTMLElement>,
      lines[at].parentElement,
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

export function InboxLines({
  sections,
  done,
  current,
  select,
  openTask,
  mark,
  more,
  partial,
  count,
  spam,
}: {
  sections: Sections;
  // What is taken for spam, which takes no mark.
  spam: { open: boolean; toggle: () => void; groups: readonly Group[] };
  // Said over the reader's turn in place of how many lines it lists.
  count?: number;
  done: {
    open: boolean;
    toggle: () => void;
    groups: readonly Group[];
    // Absent where not all of them have been read.
    count?: number;
    more?: () => void;
  };
  current?: string;
  select: (group: Group) => void;
  openTask: (task: OwnTask) => void;
  mark: (rows: readonly InboxRow[], marks: Marks) => void;
  more?: () => void;
  // Not all of it was read, so nothing is said to be missing.
  partial?: boolean;
}) {
  const { t } = useEnv();
  const { yours, news } = sections;
  const line = (group: Group, putAway = false, begun?: OwnTask["begun"]) => (
    <Line
      group={group}
      begun={begun}
      actions={
        spam.groups.includes(group) ? [] : marksOf(group, putAway, t, mark)
      }
      current={current === group.key}
      select={() => select(group)}
    />
  );
  const lines = (groups: readonly Group[], label: string, putAway = false) => (
    <ul aria-label={label} className="flex flex-col">
      {groups.map((group) => (
        <li key={group.key}>{line(group, putAway)}</li>
      ))}
    </ul>
  );
  const parts: ReactNode[] = [];
  const part = (key: string, heading: ReactNode, body: ReactNode) => {
    if (parts.length > 0) parts.push(<InboxRule key={`${key}-rule`} />);
    parts.push(
      <div key={key}>
        {heading}
        {body}
      </div>,
    );
  };
  if (yours.length > 0)
    part(
      "yours",
      <InboxGroupHeading
        icon={<StageGlyph stage="yours" />}
        label={t("arrivals.yours")}
        count={count ?? yours.length}
        yours
      />,
      <ul aria-label={t("arrivals.yours")} className="flex flex-col">
        {yours.map(({ key, group, task }) => (
          <li key={key}>
            {group ? (
              line(group, false, task?.begun)
            ) : (
              <TaskLine task={task!} open={() => openTask(task!)} />
            )}
          </li>
        ))}
      </ul>,
    );
  if (news.length > 0)
    part(
      "news",
      <InboxGroupHeading
        icon={<NewsGlyph />}
        label={t("arrivals.news")}
        count={news.length}
      />,
      lines(news, t("arrivals.news")),
    );
  const empty =
    parts.length === 0 && done.groups.length === 0 && spam.groups.length === 0;
  return (
    <div className="flex min-w-0 flex-col" onKeyDown={walk}>
      {empty && !partial && (
        <p role="note" className="px-3 py-2 text-sm text-muted-foreground">
          {t("arrivals.empty")}
        </p>
      )}
      {parts}
      {more && <More load={more} />}
      {done.groups.length > 0 && (
        <>
          {parts.length > 0 && <InboxRule />}
          <Folded
            fold={done}
            label={t("arrivals.done")}
            action={
              done.open
                ? t("arrivals.hideDone")
                : done.count === undefined
                  ? t("arrivals.showDone")
                  : t("arrivals.showDoneCount", { n: String(done.count) })
            }
          />
        </>
      )}
      {done.open && (
        <>
          {lines(done.groups, t("arrivals.done"), true)}
          {done.more && <More load={done.more} />}
        </>
      )}
      {spam.groups.length > 0 && (
        <>
          {(parts.length > 0 || done.groups.length > 0) && <InboxRule />}
          <Folded
            fold={spam}
            label={t("arrivals.spam")}
            action={
              spam.open
                ? t("arrivals.hideSpam")
                : t("arrivals.showSpam", { n: String(spam.groups.length) })
            }
          />
          {spam.open && lines(spam.groups, t("arrivals.spam"))}
        </>
      )}
    </div>
  );
}

// A part of the list that is out of the way until it is asked for.
function Folded({
  fold,
  label,
  action,
}: {
  fold: { open: boolean; toggle: () => void };
  label: string;
  action: string;
}) {
  return (
    <button
      type="button"
      aria-expanded={fold.open}
      onClick={fold.toggle}
      className={inboxDone}
    >
      <InboxDoneLabel label={label} action={action} />
    </button>
  );
}

function More({ load }: { load: () => void }) {
  const { t } = useEnv();
  return (
    <Button
      variant="ghost"
      size="sm"
      onClick={load}
      className="self-start touch:h-11"
    >
      {t("arrivals.more")}
    </Button>
  );
}

// A move's word gives way to "in progress" once the reader has begun
// the task; a question or a comment still says what came.
const MOVES = new Set(["assign", "return", "reopen", "change"]);

function Line({
  group,
  begun,
  current,
  select,
  actions,
}: {
  group: Group;
  begun: OwnTask["begun"];
  actions: readonly RowAction[];
  current: boolean;
  select: () => void;
}) {
  const { t, when } = useEnv();
  const head = headOf(group);
  const last = group.rows[group.rows.length - 1];
  const toAll = head.what === "announcement";
  const off = group.rows.find(putOff)?.later;
  return (
    <InboxListRow
      actions={actions}
      id={group.key}
      current={current}
      open={select}
      more={t("arrivals.menu.more")}
      className={tall}
      avatar={<RowFace row={head} />}
      title={titleOf(t, head)}
      mark={
        group.rows.some((row) => !row.read)
          ? t("arrivals.unreadMark")
          : undefined
      }
      time={when(last.at)}
      sender={senderOf(t, head, group.rows)}
      affiliation={
        toAll ? (
          <span className="truncate text-muted-foreground">
            {t("arrivals.everyone")}
          </span>
        ) : (
          <Affiliation from={head.from} space={head.space} />
        )
      }
      reason={
        off
          ? t("arrivals.why.later", { when: when(off) })
          : begun && MOVES.has(head.what) && !open(head)
            ? t(BEGUN[begun])
            : whyOf(t, head, group.rows.length)
      }
    />
  );
}

// An announcement, and a row no one is named as sending, is from the
// organization itself, so its mark stands where a face would.
export function RowFace({ row }: { row: InboxRow }) {
  if (row.space && !row.space.own && (row.what === "announcement" || !row.from))
    return (
      <span
        aria-hidden
        className={`flex size-9 shrink-0 items-center justify-center rounded-row text-sm font-semibold uppercase ${orgColor(row.space.id)}`}
      >
        {[...row.space.name][0]}
      </span>
    );
  if (!row.from) return <span aria-hidden className="size-9 shrink-0" />;
  return <Face sender={row.from} />;
}

// What a line says of the reader's own begun task, in the task screens'
// words.
const BEGUN = {
  doing: "arrivals.why.doing",
  waiting: "arrivals.why.wait",
} as const;

function TaskLine({ task, open }: { task: OwnTask; open: () => void }) {
  const { t, when } = useEnv();
  return (
    <InboxListRow
      id={task.link}
      open={open}
      more=""
      className={tall}
      avatar={<Face sender={task.from} />}
      title={task.title}
      time={when(task.at)}
      sender={task.from.name}
      affiliation={task.space && <SpaceBadge space={task.space} />}
      reason={t(task.begun ? BEGUN[task.begun] : "arrivals.why.assign")}
    />
  );
}

function NewsGlyph() {
  return (
    <svg
      aria-hidden
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      className="size-3.75 shrink-0 text-muted-foreground"
    >
      <circle cx="8" cy="8" r="6.2" />
      <path d="M8 7.4v3.4M8 5.2v.1" />
    </svg>
  );
}
