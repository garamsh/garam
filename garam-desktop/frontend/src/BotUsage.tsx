import { useCallback } from "react";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";
import { usePolled } from "./usePolled";
import type { BotUsage as Usage } from "./organization";

// What each notice the organization was told reads as.
const NOTICES: Record<string, Word> = {
  warning: "usage.warning",
  limit: "usage.limit",
  stopped: "usage.stopped",
};

// What each notice naming a bot reads as, one for each stop or refusal:
// a workspace stopped for its egress (garam#2902), a bot refused past
// the plan's cap of concurrent bots (garam#2744), a workspace stopped
// because it filled the disk the plan gives it (garam#2747).
const BOT_NOTICES: Record<string, Word> = {
  "egress-limit": "usage.egressLimit",
  "concurrent-bot-cap": "usage.concurrentBotCap",
  "disk-full": "usage.diskFull",
};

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
  const t = useT();
  const { date } = useFormat();
  const noticeWords = (notice: NonNullable<Usage["notices"]>[number]) =>
    BOT_NOTICES[notice.kind]
      ? t(BOT_NOTICES[notice.kind], { bot: notice.bot ?? "" })
      : NOTICES[notice.kind]
        ? t(NOTICES[notice.kind])
        : notice.kind;
  const read = useCallback(() => core.botUsage(org), [core, org]);
  const { data: usage, failure } = usePolled(read);
  if (failure)
    return (
      <p role="alert" className="text-xs text-danger">
        {t("usage.readFailed", { reason: failure })}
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
    <section aria-label={t("usage.title")} className="flex flex-col gap-1.5">
      <p className="flex items-baseline gap-2 text-sm">
        <span className="font-medium">{t("usage.title")}</span>
        <span className="text-muted-foreground">
          {t("usage.hours", { used: usage.hours, limit: usage.limit })}
        </span>
      </p>
      <div
        role="progressbar"
        aria-label={t("usage.used")}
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
          {t("usage.usedUp")}
        </p>
      )}
      {usage.state === "warning" && (
        <p role="status" className="text-xs text-warn">
          {t("usage.close")}
        </p>
      )}
      {(usage.notices ?? []).length > 0 && (
        <ul
          aria-label={t("usage.notices")}
          className="text-xs text-muted-foreground"
        >
          {(usage.notices ?? []).map((notice) => (
            <li key={`${notice.kind}-${notice.bot ?? ""}-${notice.at}`}>
              {noticeWords(notice)} ·{" "}
              {date(notice.at, { month: "short", day: "numeric" })}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
