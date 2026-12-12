import { usePolled } from "./usePolled";
import { useCallback } from "react";
import type { BotUsage as Usage } from "./organization";

// What each notice the organization was told reads as.
const NOTICES: Record<string, string> = {
  warning: "Warning",
  limit: "Limit reached",
  stopped: "Bots stopped",
};

const day = (at: string) =>
  new Date(at).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });

// The organization's bot-hours of the month against its limit, with
// what the organization was told. The bar turns at the warning and at
// the limit.
export function BotUsage({
  core,
  org,
}: {
  core: { botUsage: (org: string) => Promise<Usage> };
  org: string;
}) {
  const read = useCallback(() => core.botUsage(org), [core, org]);
  const { data: usage, failure } = usePolled(read);
  if (failure)
    return (
      <p role="alert" className="text-xs text-danger">
        Couldn’t read the bot usage: {failure}
      </p>
    );
  if (!usage) return null;
  const share = usage.limit > 0 ? Math.min(1, usage.hours / usage.limit) : 1;
  const tone =
    usage.state === "limit"
      ? "bg-danger"
      : usage.state === "warning"
        ? "bg-warn"
        : "bg-foreground";
  return (
    <section aria-label="Bot usage" className="flex flex-col gap-1.5">
      <p className="flex items-baseline gap-2 text-sm">
        <span className="font-medium">Bot usage</span>
        <span className="text-muted-foreground">
          {usage.hours} of {usage.limit} hours this month
        </span>
      </p>
      <div
        role="progressbar"
        aria-label="Bot hours used"
        aria-valuemin={0}
        aria-valuemax={usage.limit}
        aria-valuenow={Math.min(usage.hours, usage.limit)}
        className="h-1.5 w-full max-w-sm overflow-hidden rounded-full bg-muted"
      >
        <div
          className={`h-full ${tone}`}
          style={{ width: `${share * 100}%` }}
        />
      </div>
      {usage.state === "limit" && (
        <p role="status" className="text-xs text-danger">
          The limit is used up; the bots stay stopped until next month.
        </p>
      )}
      {usage.state === "warning" && (
        <p role="status" className="text-xs text-warn">
          Close to the limit.
        </p>
      )}
      {(usage.notices ?? []).length > 0 && (
        <ul aria-label="Notices" className="text-xs text-muted-foreground">
          {(usage.notices ?? []).map((notice) => (
            <li key={`${notice.kind}-${notice.at}`}>
              {NOTICES[notice.kind] ?? notice.kind} · {day(notice.at)}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
