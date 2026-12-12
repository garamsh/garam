import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useState } from "react";

import type { AccessLog, AuditRecord, BotAccess } from "./administration";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Core } from "./place";

const ACTORS: Record<string, Word> = {
  owner: "access.actor.owner",
  personal_bot: "access.actor.personal_bot",
};
const TARGETS: Record<string, Word> = {
  mailbox: "access.target.mailbox",
  chat: "access.target.chat",
  credential: "access.target.credential",
};

// What the access log read answers: absent until the core answers.
export type AccessRead = { data?: AccessLog; failure?: string };

// One opening, in words. An actor or a target the app has no word for
// is shown as it came.
export function accessLine(t: ReturnType<typeof useT>, e: BotAccess): string {
  return t("access.line", {
    actor: ACTORS[e.actor] ? t(ACTORS[e.actor]) : e.actor,
    bot: e.botName || e.bot,
    target: TARGETS[e.target] ? t(TARGETS[e.target]) : e.target,
  });
}

// The registrations whose log the organization did not answer, each
// with its own note; the rest of the log stands.
export function AccessUnread({ log }: { log?: AccessLog }) {
  const t = useT();
  if (!log?.unread.length) return null;
  return (
    <ul className="flex flex-col gap-1">
      {log.unread.map((u) => (
        <li key={u.bot} role="alert" className="text-xs text-danger">
          {t("access.unread", { bot: u.botName || u.bot, reason: u.reason })}
        </li>
      ))}
    </ul>
  );
}

// Every time the owner of a computer opened a bot running on it, and
// the organization's audit records under it. Both are the
// organization's to answer, and its refusal stands (#2838).
export function OrgAccess({
  core,
  org,
  opened,
}: {
  core: Core;
  org: string;
  // The shell of the Admin reads the log once for this screen and the
  // overview.
  opened: AccessRead;
}) {
  const t = useT();
  const { dateTime } = useFormat();
  return (
    <section
      aria-label={t("admin.access")}
      className="flex max-w-3xl flex-col gap-4"
    >
      <h1 className="text-2xl font-bold tracking-tight">{t("admin.access")}</h1>
      <p className="text-sm text-muted-foreground">{t("access.desc")}</p>
      {opened.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("access.readFailed", { reason: opened.failure })}
        </p>
      )}
      <AccessUnread log={opened.data} />
      {opened.data && !opened.data.entries.length && (
        <p className="text-sm text-muted-foreground">{t("access.none")}</p>
      )}
      {!!opened.data?.entries.length && (
        <ul className="divide-y rounded-xl border bg-card">
          {opened.data.entries.map((e) => (
            <li key={e.id} className="flex items-center gap-3 px-4 py-3">
              <span className="min-w-0 flex-1 text-sm">{accessLine(t, e)}</span>
              <time
                dateTime={e.openedAt}
                className="text-xs text-muted-foreground"
              >
                {dateTime(e.openedAt)}
              </time>
            </li>
          ))}
        </ul>
      )}
      <Audit core={core} org={org} />
    </section>
  );
}

// The audit records, a page at a time, newest first.
function Audit({ core, org }: { core: Core; org: string }) {
  const t = useT();
  const { dateTime } = useFormat();
  const [pages, setPages] = useState<AuditRecord[]>([]);
  const [next, setNext] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const [loaded, setLoaded] = useState(false);
  const [working, setWorking] = useState(false);
  const load = useCallback(
    (token: string) => {
      setWorking(true);
      core.auditRecords(org, token).then(
        (page) => {
          setPages((before) => [...before, ...(page.records ?? [])]);
          setNext(page.next || undefined);
          setFailure(undefined);
          setLoaded(true);
          setWorking(false);
        },
        (error: unknown) => {
          setFailure(message(error));
          setWorking(false);
        },
      );
    },
    [core, org],
  );
  // The first page is read when the section opens.
  useEffect(() => load(""), [load]);
  return (
    <div className="flex flex-col gap-1">
      <h2 className="text-xs font-semibold text-muted-foreground">
        {t("access.audit")}
      </h2>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("access.readFailed", { reason: failure })}
        </p>
      )}
      {loaded && !pages.length && (
        <p className="text-sm text-muted-foreground">{t("access.auditNone")}</p>
      )}
      {!!pages.length && (
        <ul className="divide-y rounded-xl border bg-card">
          {pages.map((r) => (
            <li key={r.id} className="flex items-center gap-3 px-4 py-3">
              <span className="min-w-0 flex-1 truncate text-sm">
                {t("access.auditLine", {
                  subject: r.subject,
                  action: r.action,
                  outcome: r.outcome,
                })}
                {r.count > 1 && ` ×${r.count}`}
              </span>
              <time
                dateTime={r.lastAt}
                className="text-xs text-muted-foreground"
              >
                {dateTime(r.lastAt)}
              </time>
            </li>
          ))}
        </ul>
      )}
      {next && (
        <Button
          variant="ghost"
          size="sm"
          className="self-start px-0"
          disabled={working}
          onClick={() => load(next)}
        >
          {t("access.more")}
        </Button>
      )}
    </div>
  );
}
