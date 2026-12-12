import type { Metadata } from "next";
import Link from "next/link";

import { Card } from "@garam/design/ui/card";
import { Banner } from "@garam/design/components/banner";
import { Button } from "@garam/design/ui/button";
import {
  getOrg,
  lookupAgents,
  lookupBotCreationRequests,
  lookupBotRegistrations,
  lookupOrgMembers,
  lookupPendingInvitations,
  lookupProducts,
  slugFromGrn,
  type RefusableRead,
} from "@/features/orgs";
import { formatTime } from "@/lib/format-time";
import { readLocale } from "@/lib/locale-server";
import { translator, type MessageKey, type Translate } from "@/lib/messages";

import { ApiUnreachable } from "../../../_components/api-unreachable";
import { orgHref } from "../../../_components/navigation";
import { PageHeader } from "../../../_components/page-header";
import { RefusedRead } from "../../../_components/refused-read";
import { Section } from "../../../_components/section";

/** Head metadata for the overview route, in the request's language. */
export async function generateMetadata(): Promise<Metadata> {
  return { title: translator(await readLocale())("admin.overview.pageTitle") };
}

type Params = { params: Promise<{ org: string }> };

type SubjectKey = Extract<MessageKey, `admin.overview.subject.${string}`>;

/** Says why a part of the overview could not be shown. */
function Unread({
  read,
  subject,
  t,
}: {
  read: RefusableRead<unknown>;
  subject: SubjectKey;
  t: Translate;
}) {
  if (read.status === "ok") return null;
  return read.status === "unreachable" ? (
    <Banner tone="warn" title={t("admin.overview.unreachable")} />
  ) : (
    <Banner
      tone="info"
      title={t("admin.overview.partRefused", { subject: t(subject) })}
    />
  );
}

/** One figure of the organization and the line that qualifies it. */
function Stat({
  href,
  label,
  value,
  detail,
}: {
  href: string;
  label: string;
  value: number | null;
  detail: string | null;
}) {
  return (
    <Card className="gap-1 p-4">
      <Link
        href={href}
        className="self-start rounded-sm text-muted-foreground outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"
      >
        {label}
      </Link>
      <span className="text-2xl font-semibold tabular-nums">
        {value ?? "—"}
      </span>
      <span className="text-sm text-muted-foreground">{detail ?? " "}</span>
    </Card>
  );
}

/** One thing waiting on the administrator, with the page that settles it. */
type Need = {
  key: string;
  title: string;
  detail: string;
  href: string;
  action: string;
};

/**
 * Admin's overview: the organization in four figures and what waits
 * on an administrator — bot applications to review and invitations no
 * one has accepted. Every figure and row is read from the API; a read
 * garam refused or never answered leaves its part out and says so,
 * rather than counting it as zero. No activity feed is shown, since
 * garam records none to read. The organization is read for itself, so
 * one the caller cannot read answers 404 (ADR-0011).
 */
export default async function OverviewPage({ params }: Params) {
  const { org } = await params;
  const locale = await readLocale();
  const t = translator(locale);
  const [
    organization,
    members,
    invitations,
    agents,
    registrations,
    asked,
    products,
  ] = await Promise.all([
    getOrg(org),
    lookupOrgMembers(org),
    lookupPendingInvitations(org),
    lookupAgents(org),
    lookupBotRegistrations(org),
    lookupBotCreationRequests(org),
    lookupProducts(org),
  ]);

  if (organization.status === "unreachable") {
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title={t("admin.overview.title")} />
        <ApiUnreachable subject="this organization" />
      </div>
    );
  }

  if (
    [members, invitations, agents, registrations, asked, products].every(
      (read) => read.status === "forbidden",
    )
  ) {
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title={t("admin.overview.title")} />
        <RefusedRead subject="this organization's overview" />
      </div>
    );
  }

  const applications =
    registrations.status === "ok"
      ? registrations.data.filter((bot) => bot.state === "requested")
      : null;
  const registered =
    registrations.status === "ok"
      ? registrations.data.filter((bot) => bot.state === "active").length
      : null;
  const open =
    asked.status === "ok"
      ? asked.data.filter((request) => request.state === "asked").length
      : null;

  const needs: Need[] = [
    ...(applications ?? []).map((bot) => ({
      key: `bot-${bot.grn}`,
      title: t("admin.overview.applied", {
        owner: bot.owner.name,
        bot: bot.name,
      }),
      detail: t("admin.overview.appliedDetail", {
        place: t(`registeredBots.runsOn.${bot.runsOn ?? "unset"}`),
        isolation: t(`registeredBots.isolation.${bot.isolation ?? "unset"}`),
      }),
      href: orgHref(org, `registered-bots/${slugFromGrn(bot.grn)}`),
      action: t("admin.overview.review"),
    })),
    ...(invitations.status === "ok" ? invitations.data : []).map(
      (invitation) => ({
        key: `invitation-${invitation.id}`,
        title: t("admin.overview.invitation", {
          role: t(`shared.role.${invitation.role}`),
        }),
        detail: t("admin.overview.invitationDetail", {
          when: formatTime(invitation.createdAt, { locale })?.relative ?? "",
        }),
        href: orgHref(org, "members"),
        action: t("admin.overview.open"),
      }),
    ),
  ];

  const requestsDetail =
    applications !== null && open !== null
      ? t("admin.overview.requestsDetail", {
          applications: applications.length,
          asked: open,
        })
      : null;

  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={t("admin.overview.title")}>
        <Button asChild variant="outline">
          <Link href={orgHref(org, "registered-bots")}>
            {t("admin.overview.inviteBot")}
          </Link>
        </Button>
        <Button asChild>
          <Link href={orgHref(org, "members")}>
            {t("admin.overview.inviteMember")}
          </Link>
        </Button>
      </PageHeader>

      <section
        aria-label={t("admin.overview.stats")}
        className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4"
      >
        <Stat
          href={orgHref(org, "members")}
          label={t("admin.overview.people")}
          value={members.status === "ok" ? members.data.length : null}
          detail={
            invitations.status === "ok"
              ? t("admin.overview.peopleWaiting", {
                  count: invitations.data.length,
                })
              : null
          }
        />
        <Stat
          href={orgHref(org, "agents")}
          label={t("admin.overview.bots")}
          value={agents.status === "ok" ? agents.data.length : null}
          detail={
            registered === null
              ? null
              : t("admin.overview.botsRegistered", { count: registered })
          }
        />
        <Stat
          href={orgHref(org, "requests")}
          label={t("admin.overview.requests")}
          value={
            applications !== null && open !== null
              ? applications.length + open
              : null
          }
          detail={requestsDetail}
        />
        <Stat
          href={orgHref(org, "products")}
          label={t("admin.overview.products")}
          value={products.status === "ok" ? products.data.length : null}
          detail={
            products.status === "ok"
              ? t("admin.overview.productsOpen", {
                  count: products.data.reduce(
                    (sum, product) => sum + product.openItems,
                    0,
                  ),
                })
              : null
          }
        />
      </section>

      <Unread read={members} subject="admin.overview.subject.members" t={t} />
      <Unread read={agents} subject="admin.overview.subject.bots" t={t} />
      <Unread
        read={registrations}
        subject="admin.overview.subject.registrations"
        t={t}
      />
      <Unread read={asked} subject="admin.overview.subject.requests" t={t} />
      <Unread read={products} subject="admin.overview.subject.products" t={t} />
      <Unread
        read={invitations}
        subject="admin.overview.subject.invitations"
        t={t}
      />

      <Section title={t("admin.overview.needs")} count={needs.length} region>
        {needs.length === 0 ? (
          <p className="text-muted-foreground">
            {t("admin.overview.needsNone")}
          </p>
        ) : (
          <ul className="flex flex-col divide-y rounded-xl border">
            {needs.map((need) => (
              <li
                key={need.key}
                className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3"
              >
                <div className="flex min-w-0 flex-1 flex-col">
                  <span className="font-medium">{need.title}</span>
                  <span className="text-sm text-muted-foreground">
                    {need.detail}
                  </span>
                </div>
                <Button asChild variant="outline" size="sm">
                  <Link href={need.href}>{need.action}</Link>
                </Button>
              </li>
            ))}
          </ul>
        )}
      </Section>
      <p className="text-sm text-muted-foreground">
        {t("admin.overview.noActivity")}
      </p>
    </div>
  );
}
