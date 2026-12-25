import { Button } from "@garam/design/ui/button";
import { useHeldScroll } from "@garam/design/hooks/use-held";
import { Skeleton } from "@garam/design/ui/skeleton";
import { useCallback, useState } from "react";

import { BotUsage } from "./BotUsage";
import { Computers } from "./Computers";
import { useFormat, useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { Members } from "./Members";
import type { Word } from "./messages.en";
import { accessLine, OrgAccess } from "./OrgAccess";
import type { AccessRead } from "./OrgAccess";
import { OProducts } from "./OProducts";
import { OrgHere } from "./OrgHere";
import { InviteMember, OrgInvitations } from "./OrgInvitations";
import { OrgRequests } from "./OrgRequests";
import type { Joined } from "./organization";
import type { Core } from "./place";
import { RegistrationState } from "./registeredBots";
import { Permissions } from "./Permissions";
import { Seats } from "./Seats";
import { useRead } from "./useRead";

export const SECTIONS = {
  overview: "admin.overview",
  members: "settings.members",
  bots: "admin.bots",
  seats: "seat.title",
  products: "menu.products",
  requests: "admin.requests",
  access: "admin.access",
  settings: "admin.settings",
} as const satisfies Record<string, Word>;

// How many of the latest openings the overview lists.
const RECENT = 5;

export type AdminSection = keyof typeof SECTIONS;
export const ADMIN_SECTIONS = Object.keys(SECTIONS) as AdminSection[];

// What an organization's owner or administrator sees of it: an
// overview, its members, the bots and clusters it holds, and its
// products, and the rules and settings of the organization (ADR-0269,
// ADR-0397, ADR-0398). Who administers nothing is shown the products
// alone, which App opens in this screen's place.
export function OrgAdmin({
  core,
  org,
  role,
  section,
  show,
  orgBots,
  changed,
}: {
  core: Core;
  org: Joined;
  role: string;
  section: AdminSection;
  show: (section: AdminSection) => void;
  // Opens the organization's bots, where one is offered to it.
  orgBots: () => void;
  changed: () => void;
}) {
  const t = useT();
  // One read of the access log serves the overview and the Access log,
  // and only while one of them is open.
  const wanted = section === "overview" || section === "access";
  const opened = useRead(
    useCallback(
      () => (wanted ? core.botAccess(org.id) : Promise.resolve(undefined)),
      [core, org.id, wanted],
    ),
  );
  // Counts the invitations made here, so the list of them is read again.
  const scrolled = useHeldScroll({ org: org.id, screen: "admin", id: section });
  const [invited, setInvited] = useState(0);
  // How many invitations wait, as their list counted them.
  const [waiting, setWaiting] = useState<number>();
  return (
    <div className="flex min-h-0 flex-1">
      <InColumn>
        <nav
          aria-label={t("admin.list", { name: org.name })}
          className="flex shrink-0 flex-col gap-0.5"
        >
          {ADMIN_SECTIONS.map((one) => (
            <button
              key={one}
              type="button"
              onClick={() => show(one)}
              aria-current={one === section || undefined}
              className={`min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${one === section ? "bg-sidebar-accent font-medium" : ""}`}
            >
              {t(SECTIONS[one])}
            </button>
          ))}
        </nav>
      </InColumn>
      <div
        ref={scrolled}
        className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-6"
      >
        {section === "overview" && (
          <Overview core={core} org={org} show={show} opened={opened} />
        )}
        {section === "members" && (
          <Members
            core={core}
            org={org.id}
            role={role}
            action={
              <InviteMember
                core={core}
                org={org.id}
                made={() => setInvited((n) => n + 1)}
              />
            }
            invited={waiting}
            invitations={
              <OrgInvitations
                key={invited}
                core={core}
                org={org.id}
                counted={setWaiting}
              />
            }
          />
        )}
        {section === "bots" && (
          <Computers core={core} org={org.id} orgBots={orgBots} />
        )}
        {section === "seats" && <Seats core={core} org={org.id} />}
        {section === "products" && <OProducts core={core} org={org.id} />}
        {section === "requests" && <OrgRequests core={core} org={org.id} />}
        {section === "access" && (
          <OrgAccess core={core} org={org.id} opened={opened} />
        )}
        {section === "settings" && (
          <>
            <h1 className="screen-title">{t("admin.settings")}</h1>
            <Permissions core={core} org={org.id} />
            <OrgHere core={core} org={org} changed={changed} />
          </>
        )}
      </div>
    </div>
  );
}

function Overview({
  core,
  org,
  show,
  opened,
}: {
  core: Core;
  org: Joined;
  show: (section: AdminSection) => void;
  opened: AccessRead;
}) {
  const t = useT();
  const { dateTime } = useFormat();
  const people = useRead(
    useCallback(() => core.members(org.id), [core, org.id]),
  );
  const held = useRead(
    useCallback(() => core.computers(org.id), [core, org.id]),
  );
  // The bots of this organization that work on this PC.
  const registered = useRead(core.registrations);
  const here = (registered.data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state === RegistrationState.StateActive,
  ).length;
  // What waits for an administrator, and what happened last.
  const offers = useRead(
    useCallback(() => core.orgRegistrations(org.id), [core, org.id]),
  );
  const invites = useRead(
    useCallback(() => core.orgInvitations(org.id), [core, org.id]),
  );
  const applications = (offers.data ?? []).filter(
    (r) => r.state === "requested",
  );
  const waiting = invites.data?.length ?? 0;
  const failure =
    people.failure ??
    held.failure ??
    offers.failure ??
    invites.failure ??
    opened.failure;
  // A card opens its section as a whole; its count holds its place
  // while it is read.
  const card = (
    title: string,
    value: number | undefined,
    open: () => void,
    line = "",
  ) => (
    <button
      type="button"
      onClick={open}
      className="flex flex-col items-start gap-1 rounded-xl border bg-card p-4 text-left transition-colors outline-none hover:bg-muted/50 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <span className="text-xs font-semibold text-muted-foreground">
        {title}
      </span>
      {value === undefined ? (
        <Skeleton className="my-1 h-6 w-8" />
      ) : (
        <span className="text-2xl font-bold">{value}</span>
      )}
      {line && <span className="text-xs text-muted-foreground">{line}</span>}
    </button>
  );
  return (
    <section aria-label={t("admin.overview")} className="flex flex-col gap-4">
      <div className="flex items-center gap-3">
        <h1 className="screen-title">{t("admin.overview")}</h1>
        <div className="ml-auto">
          <InviteMember core={core} org={org.id} made={invites.refresh} />
        </div>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("admin.readFailed", { reason: failure })}
        </p>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {card(
          t("admin.people"),
          people.data?.length,
          () => show("members"),
          waiting ? t("admin.invitesWaiting", { count: String(waiting) }) : "",
        )}
        {card(
          t("admin.botCount"),
          held.data && (held.data.bots?.length ?? 0),
          () => show("bots"),
          here > 0 ? t("admin.botsHere", { count: String(here) }) : "",
        )}
        {card(t("admin.requests"), offers.data && applications.length, () =>
          show("requests"),
        )}
      </div>
      {(applications.length > 0 || waiting > 0) && (
        <section className="flex flex-col gap-1">
          <h2 className="text-xs font-semibold text-muted-foreground">
            {t("admin.needs")}
          </h2>
          <ul className="flex flex-col gap-1">
            {applications.map((r) => (
              <li key={r.slug} className="flex items-center gap-3 text-sm">
                <span className="min-w-0 flex-1">
                  {t("admin.needsApplied", {
                    owner: r.ownerName,
                    name: r.name,
                  })}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => show("requests")}
                >
                  {t("admin.review")}
                </Button>
              </li>
            ))}
            {!!waiting && (
              <li className="flex items-center gap-3 text-sm">
                <span className="min-w-0 flex-1">
                  {t("admin.needsInvites", { count: String(waiting) })}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => show("members")}
                >
                  {t("admin.openMembers")}
                </Button>
              </li>
            )}
          </ul>
        </section>
      )}
      {opened.data && opened.data.entries.length > 0 && (
        <section className="flex flex-col gap-1">
          <h2 className="text-xs font-semibold text-muted-foreground">
            {t("admin.recent")}
          </h2>
          <ul className="flex flex-col gap-1">
            {(opened.data?.entries ?? []).slice(0, RECENT).map((e) => (
              <li key={e.id} className="flex items-center gap-3 text-sm">
                <span className="min-w-0 flex-1">{accessLine(t, e)}</span>
                <time
                  dateTime={e.openedAt}
                  className="text-xs text-muted-foreground"
                >
                  {dateTime(e.openedAt)}
                </time>
              </li>
            ))}
          </ul>
        </section>
      )}
      <BotUsage core={core} org={org.id} />
    </section>
  );
}
