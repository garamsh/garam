import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";
import {
  CalendarIcon,
  type LucideIcon,
  SparklesIcon,
  SquareCheckBigIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef } from "react";

import { readApplications } from "../inbox/applications";
import { sentWhen } from "../lib/sentWhen";
import {
  type CoworkCore,
  type CoworkNode,
  MEMORY,
  NodeType,
  TRASH,
} from "../core/coworkCore";
import { useDue } from "../cowork/CoworkItem";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import type { Joined } from "../core/organization";
import type { Core } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { useRead } from "../lib/useRead";

// An organization's home (ADR-0364, S3·1): its name and size, the
// applications the person may answer, and what is the person's today, one line
// each: the next to-do, the next meeting and the last page a bot
// changed. With none of them there is nothing to look at, and the
// home gives way to the organization's Chat.
export function OrgHome({
  core,
  org,
  account,
  review,
  openNode,
  nothing,
}: {
  core: Core & CoworkCore;
  org: Joined;
  // Who is signed in, empty until known.
  account: string;
  // Opens the Inbox, where applications wait.
  review: () => void;
  openNode: (id: string) => void;
  // Told once the home has read that it has nothing to show.
  nothing: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const due = useDue();
  const members = useRead(
    useCallback(() => core.members(org.id), [core, org.id]),
  );
  const registered = useRead(core.registrations);
  // The same list the Inbox answers from.
  const applications = useRead(
    useCallback(
      () => readApplications(core, account, [org.id]),
      [core, account, org.id],
    ),
  );
  const cowork = useMemo(() => core.coworkSpace(org.id), [core, org.id]);
  const todos = useRead(cowork.myTodos);
  const schedule = useRead(cowork.mySchedule);
  const tree = useRead(cowork.tree);
  const people = useRead(cowork.people);

  const ours = (registered.data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state === RegistrationState.StateActive,
  );
  const waiting = applications.data?.list ?? [];
  const unread =
    applications.failure ??
    (applications.data?.failure === undefined
      ? undefined
      : message(applications.data.failure, t));
  const now = new Date();
  const todo = todos.data?.[0];
  const next = schedule.data?.find(
    (n) => n.schedule && new Date(n.schedule.start) >= now,
  );
  const bots = new Map(
    (people.data ?? []).filter((p) => p.bot).map((p) => [p.id, p.name]),
  );
  const byBot = (tree.data ?? [])
    .filter(
      (n) =>
        n.type !== NodeType.NodeDrawer &&
        !n.path.startsWith(`${TRASH}/`) &&
        !n.path.startsWith(`${MEMORY}/`) &&
        bots.has(n.editor),
    )
    .sort((a, b) => b.changedAt.localeCompare(a.changedAt))[0];
  // Every read answered, a failed one included: a home that cannot be
  // read whole still shows what it read.
  const read = [todos, schedule, tree, people, applications].every(
    (one) => one.data !== undefined || one.failure !== undefined,
  );
  const failures = [
    ...[todos, schedule, tree, people].map((one) => one.failure),
    unread,
  ].filter(Boolean);
  const failed = failures.length > 0;
  const empty =
    read && !failed && !todo && !next && !byBot && waiting.length === 0;
  // Told once: the screen it gives way to replaces this one.
  const told = useRef(false);
  useEffect(() => {
    if (!empty || told.current) return;
    told.current = true;
    nothing();
  }, [empty, nothing]);

  const rows: Row[] = [];
  if (todo)
    rows.push({
      node: todo,
      icon: SquareCheckBigIcon,
      tone: "bg-ok/10 text-ok",
      line: todo.name,
      aside: due(todo.todo?.due),
    });
  if (next?.schedule)
    rows.push({
      node: next,
      icon: CalendarIcon,
      tone: "bg-primary/10 text-primary",
      line: next.name,
      aside: format.dateTime(next.schedule.start, {
        weekday: "short",
        hour: "numeric",
        minute: "2-digit",
      }),
    });
  if (byBot)
    rows.push({
      node: byBot,
      icon: SparklesIcon,
      tone: "bg-warning/10 text-warning",
      line: t("orgHome.botChanged", {
        bot: bots.get(byBot.editor) ?? "",
        page: byBot.name,
      }),
      aside: sentWhen(byBot.changedAt, now, format),
    });

  return (
    <div className="flex flex-col gap-8">
      <header className="flex flex-col gap-1">
        <h1 className="screen-title">{org.name}</h1>
        {registered.data && members.data && (
          <p className="text-sm text-muted-foreground">
            {t("orgHome.size", {
              bots: ours.length,
              people: members.data.length,
            })}
          </p>
        )}
      </header>

      {waiting.length > 0 && (
        <section
          aria-label={t("orgHome.needsYou")}
          className="flex flex-col gap-3"
        >
          <h2 className="text-sm font-semibold">{t("orgHome.needsYou")}</h2>
          <ul className="divide-y rounded-xl border">
            {waiting.map(({ seat }) => (
              <li key={seat.id} className="flex items-center gap-3 px-4 py-3">
                <span className="min-w-0 flex-1 truncate text-sm">
                  {t("seat.applied.subject", {
                    member: seat.request!.member,
                    name: seat.name,
                  })}
                </span>
                <Button size="sm" variant="outline" onClick={review}>
                  {t("orgHome.review")}
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {!read ? (
        <div role="status" aria-busy className="flex flex-col gap-2">
          <span className="sr-only">{t("orgHome.reading")}</span>
          <Skeleton className="h-14 rounded-xl" />
          <Skeleton className="h-14 rounded-xl" />
          <Skeleton className="h-14 rounded-xl" />
        </div>
      ) : (
        rows.length > 0 && (
          <ul aria-label={t("orgHome.today")} className="flex flex-col gap-2">
            {rows.map(({ node, icon: Icon, tone, line, aside }) => (
              <li key={node.id}>
                <button
                  type="button"
                  onClick={() => openNode(node.id)}
                  className="flex w-full items-center gap-3.5 rounded-xl border bg-card px-4 py-3 text-left transition-[background-color,box-shadow] hover:bg-muted/40 hover:shadow-sm"
                >
                  <span
                    aria-hidden
                    className={`flex size-9 shrink-0 items-center justify-center rounded-lg ${tone}`}
                  >
                    <Icon className="size-[1.125rem]" />
                  </span>
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {line}
                  </span>
                  {aside && (
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {aside}
                    </span>
                  )}
                </button>
              </li>
            ))}
          </ul>
        )
      )}
      {failed && (
        <p role="alert" className="text-xs text-danger">
          {t("orgHome.readFailed", {
            reason: failures.join("; "),
          })}
        </p>
      )}
    </div>
  );
}

// One line of the home's today.
interface Row {
  node: CoworkNode;
  icon: LucideIcon;
  // The icon's colours, by what the line is.
  tone: string;
  line: string;
  aside: string;
}
