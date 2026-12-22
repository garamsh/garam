import { ChevronRightIcon } from "lucide-react";
import { useEffect, useState } from "react";

import type { Done, Live } from "./activity";
import { type Event, EventKind } from "./hub";
import { useFormat, useT } from "./i18n";
import type { Names } from "./names";

// A length of time as the lines below say it.
function useLength() {
  const t = useT();
  return (seconds: number) =>
    seconds < 60
      ? t("activity.seconds", { count: seconds })
      : t("activity.minutes", {
          minutes: Math.floor(seconds / 60),
          seconds: seconds % 60,
        });
}

function useStep(names: Names) {
  const t = useT();
  return (event: Event) =>
    event.kind === EventKind.EventToolUse
      ? t("activity.used", { tool: event.tool ?? "" })
      : t("activity.answered", {
          name: names(event.sender),
          body: event.body ?? "",
        });
}

// The one line under a message its bot has not answered yet, which
// says where it stands and the last thing it did.
export function LiveActivity({
  work,
  name,
  names,
}: {
  work: Live;
  // The bot's name.
  name: string;
  names: Names;
}) {
  const t = useT();
  const length = useLength();
  const step = useStep(names);
  const [now, setNow] = useState(Date.now);
  const working = work.state === "working";
  useEffect(() => {
    if (!working) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [working]);
  const last = work.steps.at(-1);
  return (
    <p className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
      <span
        aria-hidden
        className={`size-2 shrink-0 rounded-full ${working ? "animate-pulse bg-ok motion-reduce:animate-none" : "bg-muted-foreground/40"}`}
      />
      <span role="status" className="shrink-0">
        {working
          ? t("chat.working")
          : work.state === "queued"
            ? t("activity.queued")
            : t("conversation.waiting", { name })}
      </span>
      {working && (
        <span className="shrink-0 tabular-nums">
          ·{" "}
          {length(
            Math.max(0, Math.floor((now - Date.parse(work.since!)) / 1000)),
          )}
        </span>
      )}
      {last && <span className="truncate">· {step(last)}</span>}
    </p>
  );
}

// The finished work of one message, folded to how long it took; opened,
// what it did.
export function DoneActivity({ work, names }: { work: Done; names: Names }) {
  const t = useT();
  const format = useFormat();
  const length = useLength();
  const step = useStep(names);
  // Another bot's answer is a step, not a tool used.
  const tools = work.steps.filter(
    (event) => event.kind === EventKind.EventToolUse,
  ).length;
  const line =
    work.seconds !== undefined
      ? t("activity.worked", { time: length(work.seconds) })
      : tools
        ? t("activity.steps", { count: tools })
        : t("activity.answers", { count: work.steps.length });
  if (work.steps.length === 0) {
    return <p className="text-xs text-muted-foreground">{line}</p>;
  }
  return (
    <details className="group/work w-full text-xs text-muted-foreground">
      <summary className="flex w-fit cursor-pointer list-none items-center gap-1 rounded-sm outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring [&::-webkit-details-marker]:hidden">
        {line}
        <ChevronRightIcon
          aria-hidden
          className="size-3 transition-[rotate] group-open/work:rotate-90 motion-reduce:transition-none"
        />
      </summary>
      <ul
        aria-label={t("activity.title")}
        className="mt-1 flex flex-col gap-0.5 border-l pl-3"
      >
        {work.steps.map((event) => (
          <li key={event.id} className="break-words">
            <time dateTime={event.at}>
              {format.time(event.at, { hour: "numeric", minute: "2-digit" })}
            </time>{" "}
            {step(event)}
          </li>
        ))}
      </ul>
    </details>
  );
}
