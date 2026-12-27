import { AccessSettings } from "@garam/design/settings/access";
import { useCallback, useEffect, useState } from "react";

import type { AccessLog, AuditRecord, BotAccess } from "../core/administration";
import { auditRow } from "./auditWords";
import { useFormat, useT } from "../i18n";
import { InSettings } from "../settings/InSettings";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import { useRead } from "../lib/useRead";

const ACTORS: Record<string, Word> = {
  owner: "access.actor.owner",
  personal_bot: "access.actor.personal_bot",
};
const OPENED: Record<string, Word> = {
  mailbox: "access.opened.mailbox",
  chat: "access.opened.chat",
  credential: "access.opened.credential",
  screen: "access.opened.screen",
};

// What the access log read answers: absent until the core answers.
export type AccessRead = { data?: AccessLog; failure?: string };

// One opening, in words. An actor or a target the app has no word for
// is left out.
function opening(t: ReturnType<typeof useT>, e: BotAccess) {
  return {
    title: t(OPENED[e.target] ?? "access.opened.other", {
      bot: e.botName || e.bot,
    }),
    detail: ACTORS[e.actor] ? t(ACTORS[e.actor]) : undefined,
  };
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
  const [records, setRecords] = useState<AuditRecord[]>();
  const [next, setNext] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const [working, setWorking] = useState(false);
  // Who a record's subject is. One not read, or no member, goes unsaid.
  const people = useRead(
    useCallback(() => core.members(org), [core, org]),
  ).data;
  // A page at a time, newest first.
  const load = useCallback(
    (token: string) => {
      setWorking(true);
      core.auditRecords(org, token).then(
        (page) => {
          setRecords((before) => [...(before ?? []), ...(page.records ?? [])]);
          setNext(page.next || undefined);
          setFailure(undefined);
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
  const unread = (reason: string) => t("access.readFailed", { reason });
  return (
    <InSettings>
      <AccessSettings
        openings={opened.data?.entries.map((e) => ({
          id: String(e.id),
          ...opening(t, e),
          at: e.openedAt,
          when: dateTime(e.openedAt),
        }))}
        openingsFailure={opened.failure && unread(opened.failure)}
        records={records?.flatMap((r) => {
          const row = auditRow(
            t,
            r,
            people?.find((one) => one.id === r.subject)?.name,
          );
          return row
            ? [
                {
                  id: String(r.id),
                  ...row,
                  at: r.lastAt,
                  when: dateTime(r.lastAt),
                },
              ]
            : [];
        })}
        recordsFailure={failure && unread(failure)}
        older={next ? () => load(next) : undefined}
        busy={working}
      />
    </InSettings>
  );
}
