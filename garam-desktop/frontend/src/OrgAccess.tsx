import {
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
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
  // The log of openings, as its read stands.
  opened: AccessRead;
}) {
  const t = useT();
  const { dateTime } = useFormat();
  return (
    <SettingsPage title={t("admin.access")}>
      <SettingsSection>
        <p className="text-sm text-muted-foreground">{t("access.desc")}</p>
        {opened.failure && (
          <SettingsFailure>
            {t("access.readFailed", { reason: opened.failure })}
          </SettingsFailure>
        )}
        {opened.data && !opened.data.entries.length && (
          <p className="text-sm text-muted-foreground">{t("access.none")}</p>
        )}
        {!!opened.data?.entries.length && (
          <SettingsGroup>
            {opened.data.entries.map((e) => (
              <SettingsRow
                key={e.id}
                title={<span className="font-normal">{accessLine(t, e)}</span>}
              >
                <time
                  dateTime={e.openedAt}
                  className="text-xs text-muted-foreground"
                >
                  {dateTime(e.openedAt)}
                </time>
              </SettingsRow>
            ))}
          </SettingsGroup>
        )}
      </SettingsSection>
      <Audit core={core} org={org} />
    </SettingsPage>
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
    <SettingsSection title={t("access.audit")}>
      {failure && (
        <SettingsFailure>
          {t("access.readFailed", { reason: failure })}
        </SettingsFailure>
      )}
      {loaded && !pages.length && (
        <p className="text-sm text-muted-foreground">{t("access.auditNone")}</p>
      )}
      {!!pages.length && (
        <SettingsGroup>
          {pages.map((r) => (
            <SettingsRow
              key={r.id}
              title={
                <span className="min-w-0 truncate font-normal">
                  {t("access.auditLine", {
                    subject: r.subject,
                    action: r.action,
                    outcome: r.outcome,
                  })}
                  {r.count > 1 && ` ×${r.count}`}
                </span>
              }
            >
              <time
                dateTime={r.lastAt}
                className="text-xs text-muted-foreground"
              >
                {dateTime(r.lastAt)}
              </time>
            </SettingsRow>
          ))}
        </SettingsGroup>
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
    </SettingsSection>
  );
}
