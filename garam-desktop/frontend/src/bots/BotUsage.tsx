import { useCallback } from "react";
import { useFormat, useT } from "../i18n";
import type { Word } from "../messages.en";
import { usePolled } from "../lib/usePolled";
import type { BotUsage as Usage } from "../core/organization";

// What each notice reads as, one for each stop of a bot's workspace: for
// its egress (garam#2902), or because it filled its disk (garam#2747).
const NOTICES: Record<string, Word> = {
  "egress-limit": "usage.egressLimit",
  "disk-full": "usage.diskFull",
};

// The stops of the organization's bots' workspaces this month, as the
// notices the organization was told. garam counts no bot run time
// (ADR-0326).
export function BotUsage({
  core,
  org,
}: {
  core: { botUsage: (org: string) => Promise<Usage> };
  org: string;
}) {
  const t = useT();
  const { date } = useFormat();
  const read = useCallback(() => core.botUsage(org), [core, org]);
  const { data: usage, failure } = usePolled(read);
  if (failure)
    return (
      <p role="alert" className="text-xs text-danger">
        {t("usage.readFailed", { reason: failure })}
      </p>
    );
  if (!usage) return null;
  const notices = (usage.notices ?? []).filter(
    (notice) => NOTICES[notice.kind],
  );
  return (
    <section aria-label={t("usage.title")} className="flex flex-col gap-1.5">
      <p className="text-sm font-medium">{t("usage.title")}</p>
      {notices.length === 0 ? (
        <p className="text-xs text-muted-foreground">{t("usage.none")}</p>
      ) : (
        <ul
          aria-label={t("usage.notices")}
          className="text-xs text-muted-foreground"
        >
          {notices.map((notice) => (
            <li key={`${notice.kind}-${notice.bot}-${notice.at}`}>
              {t(NOTICES[notice.kind], { bot: notice.bot })},{" "}
              {date(notice.at, { month: "short", day: "numeric" })}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
