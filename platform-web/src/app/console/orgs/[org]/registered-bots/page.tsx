import type { Metadata } from "next";
import { headers } from "next/headers";

import { lookupBotRegistrations, lookupOrgMembers } from "@/features/orgs";
import { copyFor } from "@/app/console/orgs/[org]/registered-bots/_components/copy";
import { slugFromGrn } from "@/lib/grn";
import { resolveLocale } from "@/lib/locale";
import { checkPermissions } from "@/lib/permission-check";

import { Banner } from "@garam/design/components/banner";

import { Section } from "../../../_components/section";
import { ListPage } from "../../../_components/templates/list-page";
import { InviteBot } from "./_components/invite-bot";
import { RegisteredBotTable } from "./_components/registered-bot-table";

/** Head metadata for the registered-bots route; Next.js reads it by name. */
export const metadata: Metadata = { title: "Registered bots — garam" };

type Params = { params: Promise<{ org: string }> };

/**
 * The personal bots members have registered with, or been invited to
 * register with, the organization (ADR-0251): each with where it runs,
 * its isolation, and a place change since it was accepted. The page
 * states these and refuses nothing. A list garam refused is said, never
 * shown as empty.
 */
export default async function RegisteredBotsPage({ params }: Params) {
  const { org } = await params;
  const locale = resolveLocale((await headers()).get("accept-language"));
  const copy = copyFor(locale);
  const [registrations, members, may] = await Promise.all([
    lookupBotRegistrations(org),
    lookupOrgMembers(org),
    checkPermissions(org, { register: { action: "iam:bot.register" } }),
  ]);

  if (registrations.status === "unreachable") {
    return (
      <ListPage title={copy.title}>
        <Banner tone="warn" title={copy.unreachable} />
      </ListPage>
    );
  }
  if (registrations.status === "forbidden") {
    return (
      <ListPage title={copy.title}>
        <Banner tone="info" title={copy.readRefused} />
      </ListPage>
    );
  }

  const active = registrations.data.filter((bot) => bot.state === "active");
  const open = registrations.data.filter(
    (bot) => bot.state === "requested" || bot.state === "invited",
  );
  const invite =
    may.get("register") === "denied" || members.status !== "ok" ? undefined : (
      <InviteBot
        org={org}
        copy={copy}
        members={members.data.map((member) => ({
          grn: member.userGrn,
          label: member.nickname ?? slugFromGrn(member.userGrn),
        }))}
      />
    );

  return (
    <ListPage
      title={copy.title}
      description={copy.description}
      count={active.length}
      primaryAction={invite}
    >
      <Section title={copy.active} count={active.length} region>
        <RegisteredBotTable
          org={org}
          bots={active}
          copy={copy}
          locale={locale}
          label={copy.active}
          empty={copy.none}
        />
      </Section>
      <Section title={copy.requests} count={open.length} region>
        <RegisteredBotTable
          org={org}
          bots={open}
          copy={copy}
          locale={locale}
          label={copy.requests}
          empty={copy.noneOpen}
        />
      </Section>
    </ListPage>
  );
}
