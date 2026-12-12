import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import { useFormat, useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { Membership } from "./Membership";
import type { Word } from "./messages.en";
import { OrgHere } from "./OrgHere";
import type { Joined } from "./organization";
import type { Core } from "./place";
import { useRead } from "./useRead";

const ROLES = {
  owner: "membership.owner",
  admin: "membership.admin",
  member: "membership.member",
} as const satisfies Record<string, Word>;

// The people of an organization: who is in it and what each is, and
// what the signed-in person is to it, which they may leave. Managing
// the members is the Admin's (ADR-0269).
export function OrgPeople({
  core,
  org,
  role,
  admin,
  manage,
  changed,
}: {
  core: Core;
  org: Joined;
  // What the signed-in account is to the organization.
  role: string;
  admin: boolean;
  // Opens the Admin's members, for an administrator.
  manage: () => void;
  // Called once the person has left.
  changed: () => void;
}) {
  const t = useT();
  const { date } = useFormat();
  const { data, failure } = useRead(
    useCallback(() => core.members(org.id), [core, org.id]),
  );
  const [selected, setSelected] = useState<string>();
  const people = data ?? [];
  const chosen = people.find((m) => m.id === selected);
  return (
    <div className="flex min-h-0 flex-1">
      <InColumn>
        <nav
          aria-label={t("orgPeople.list", { name: org.name })}
          className="flex shrink-0 flex-col gap-0.5"
        >
          <button
            type="button"
            onClick={() => setSelected(undefined)}
            aria-current={!chosen || undefined}
            className={`rounded-lg px-2 py-2 text-left text-sm font-semibold hover:bg-muted/50 ${chosen ? "" : "bg-muted"}`}
          >
            {t("orgPeople.mine")}
          </button>
          <ul className="flex flex-col gap-0.5">
            {people.map((m) => (
              <li key={m.id}>
                <button
                  type="button"
                  onClick={() => setSelected(m.id)}
                  aria-current={m.id === chosen?.id || undefined}
                  className={`flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left hover:bg-muted/50 ${m.id === chosen?.id ? "bg-muted" : ""}`}
                >
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {m.name || m.id}
                    {m.you && ` ${t("orgPeople.you")}`}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {ROLES[m.role as keyof typeof ROLES]
                      ? t(ROLES[m.role as keyof typeof ROLES])
                      : m.role}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </nav>
      </InColumn>
      <div className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-6">
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {t("orgPeople.readFailed", { reason: failure })}
          </p>
        )}
        {admin && (
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            onClick={manage}
          >
            {t("orgPeople.manage")}
          </Button>
        )}
        {chosen ? (
          <section className="flex max-w-xl flex-col gap-3">
            <h1 className="text-xl font-bold">{chosen.name || chosen.id}</h1>
            <dl className="divide-y rounded-xl border bg-card text-sm">
              <div className="flex justify-between gap-3 px-4 py-3">
                <dt className="font-semibold">{t("membership.role")}</dt>
                <dd>
                  {ROLES[chosen.role as keyof typeof ROLES]
                    ? t(ROLES[chosen.role as keyof typeof ROLES])
                    : chosen.role}
                </dd>
              </div>
              <div className="flex justify-between gap-3 px-4 py-3">
                <dt className="font-semibold">{t("orgPeople.since")}</dt>
                <dd>
                  <time dateTime={chosen.since}>{date(chosen.since)}</time>
                </dd>
              </div>
            </dl>
          </section>
        ) : (
          <>
            <Membership org={org} role={role} />
            <OrgHere core={core} org={org} changed={changed} />
          </>
        )}
      </div>
    </div>
  );
}
