import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import type { Invited } from "./administration";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import { useRead } from "./useRead";

const ROLES: Record<string, Word> = {
  admin: "members.admin",
  member: "members.member",
};

// The invitations to the organization nobody used: made with a role,
// revoked while unused. A token is a bearer secret, shown once, when
// the invitation is made (ADR-0136).
export function OrgInvitations({
  core,
  org,
  changed,
}: {
  core: Core;
  org: string;
  changed?: () => void;
}) {
  const t = useT();
  const { date } = useFormat();
  const { data, failure, refresh } = useRead(
    useCallback(() => core.orgInvitations(org), [core, org]),
  );
  const [role, setRole] = useState("member");
  const [made, setMade] = useState<Invited>();
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState<string>();
  const run = (act: () => Promise<unknown>) => {
    setWorking(true);
    setProblem(undefined);
    act().then(
      () => {
        setWorking(false);
        refresh();
        changed?.();
      },
      (error: unknown) => {
        setProblem(t("requests.failed", { reason: message(error, t) }));
        setWorking(false);
      },
    );
  };
  return (
    <section
      aria-label={t("invitations.title")}
      className="flex max-w-3xl flex-col gap-3"
    >
      <h2 className="text-sm font-semibold">{t("invitations.title")}</h2>
      {(failure || problem) && (
        <p role="alert" className="text-xs text-danger">
          {problem ?? t("invitations.readFailed", { reason: failure ?? "" })}
        </p>
      )}
      {data && !data.length && (
        <p className="text-sm text-muted-foreground">{t("invitations.none")}</p>
      )}
      {!!data?.length && (
        <ul className="divide-y rounded-xl border bg-card">
          {data.map((i) => (
            <li key={i.id} className="flex items-center gap-3 px-4 py-3">
              <span className="min-w-0 flex-1 text-sm">
                {t("invitations.line", {
                  role: ROLES[i.role] ? t(ROLES[i.role]) : i.role,
                  date: date(i.expiresAt),
                })}
              </span>
              <Button
                variant="outline"
                size="sm"
                disabled={working}
                onClick={() => run(() => core.revokeInvitation(org, i.id))}
              >
                {t("invitations.revoke")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex items-end gap-2">
        <label className="flex flex-col gap-1 text-sm">
          {t("invitations.role")}
          <select
            value={role}
            onChange={(event) => setRole(event.target.value)}
            className="h-9 rounded-md border bg-background px-2 text-sm"
          >
            {Object.entries(ROLES).map(([value, word]) => (
              <option key={value} value={value}>
                {t(word)}
              </option>
            ))}
          </select>
        </label>
        <Button
          size="sm"
          disabled={working}
          onClick={() => run(async () => setMade(await core.invite(org, role)))}
        >
          {t("invitations.create")}
        </Button>
      </div>
      {made && (
        <div className="flex flex-col gap-1 rounded-md border p-3 text-sm">
          <p>{t("invitations.made")}</p>
          <code className="select-all break-all">{made.token}</code>
          <Button
            variant="ghost"
            size="sm"
            className="self-start px-0"
            onClick={() => void navigator.clipboard?.writeText(made.token)}
          >
            {t("invitations.copy")}
          </Button>
        </div>
      )}
    </section>
  );
}
