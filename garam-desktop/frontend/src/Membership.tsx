import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";
import type { Joined } from "./organization";

const ROLES = {
  owner: "membership.owner",
  admin: "membership.admin",
  member: "membership.member",
} as const satisfies Record<string, Word>;

// What the signed-in person is to the organization, as it lists them.
export function Membership({ org, role }: { org: Joined; role: string }) {
  const t = useT();
  const { date } = useFormat();
  const known = ROLES[role as keyof typeof ROLES];
  return (
    <section aria-label={t("membership.title")} className="flex flex-col gap-3">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">
        {t("membership.title")}
      </h1>
      <dl className="divide-y rounded-xl border bg-card text-sm">
        <div className="flex justify-between gap-3 px-4 py-3">
          <dt className="font-semibold">{t("membership.organization")}</dt>
          <dd>{org.name}</dd>
        </div>
        {known && (
          <div className="flex justify-between gap-3 px-4 py-3">
            <dt className="font-semibold">{t("membership.role")}</dt>
            <dd>{t(known)}</dd>
          </div>
        )}
        <div className="flex justify-between gap-3 px-4 py-3">
          <dt className="font-semibold">{t("membership.joined")}</dt>
          <dd>
            <time dateTime={org.joinedAt}>{date(org.joinedAt)}</time>
          </dd>
        </div>
      </dl>
    </section>
  );
}
