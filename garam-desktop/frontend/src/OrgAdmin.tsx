import { Button } from "@garam/design/ui/button";
import { useCallback } from "react";

import { BotUsage } from "./BotUsage";
import { Computers } from "./Computers";
import { Groups } from "./Groups";
import { useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { Members } from "./Members";
import type { Word } from "./messages.en";
import { OrgHere } from "./OrgHere";
import type { Joined } from "./organization";
import type { Core } from "./place";
import { RegistrationState } from "./registeredBots";
import { Permissions } from "./Permissions";
import { useRead } from "./useRead";

const SECTIONS = {
  overview: "admin.overview",
  members: "settings.members",
  groups: "settings.groups",
  bots: "admin.bots",
  settings: "admin.settings",
} as const satisfies Record<string, Word>;

export type AdminSection = keyof typeof SECTIONS;
export const ADMIN_SECTIONS = Object.keys(SECTIONS) as AdminSection[];

// What an organization's owner or administrator sees of it: an
// overview, its members and groups, the bots and clusters it holds, and
// the rules and settings of the organization (ADR-0269). Products are
// the Products screen's; the overview links there.
export function OrgAdmin({
  core,
  org,
  role,
  section,
  show,
  products,
  changed,
}: {
  core: Core;
  org: Joined;
  role: string;
  section: AdminSection;
  show: (section: AdminSection) => void;
  // Opens the organization's Products.
  products: () => void;
  changed: () => void;
}) {
  const t = useT();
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
              className={`rounded-lg px-2 py-2 text-left text-sm font-semibold hover:bg-muted/50 ${one === section ? "bg-muted" : ""}`}
            >
              {t(SECTIONS[one])}
            </button>
          ))}
        </nav>
      </InColumn>
      <div className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-6">
        {section === "overview" && (
          <Overview core={core} org={org} show={show} products={products} />
        )}
        {section === "members" && (
          <Members core={core} org={org.id} role={role} />
        )}
        {section === "groups" && <Groups core={core} />}
        {section === "bots" && <Computers core={core} org={org.id} />}
        {section === "settings" && (
          <>
            <OrgHere core={core} org={org} changed={changed} />
            <Permissions core={core} org={org.id} />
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
  products,
}: {
  core: Core;
  org: Joined;
  show: (section: AdminSection) => void;
  products: () => void;
}) {
  const t = useT();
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
  const failure = people.failure ?? held.failure;
  const card = (
    title: string,
    value: string,
    open: () => void,
    label: string,
    line = "",
  ) => (
    <div className="flex flex-col gap-1 rounded-xl border bg-card p-4">
      <h2 className="text-xs font-semibold text-muted-foreground">{title}</h2>
      {value && <p className="text-2xl font-bold">{value}</p>}
      {line && <p className="text-xs text-muted-foreground">{line}</p>}
      <Button
        variant="ghost"
        size="sm"
        className="self-start px-0"
        onClick={open}
      >
        {label}
      </Button>
    </div>
  );
  return (
    <section
      aria-label={t("admin.overview")}
      className="flex max-w-3xl flex-col gap-4"
    >
      <h1 className="text-2xl font-bold tracking-tight">{org.name}</h1>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("admin.readFailed", { reason: failure })}
        </p>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {card(
          t("admin.people"),
          people.data ? String(people.data.length) : "–",
          () => show("members"),
          t("admin.openMembers"),
        )}
        {card(
          t("admin.bots"),
          held.data ? String(held.data.bots?.length ?? 0) : "–",
          () => show("bots"),
          t("admin.openBots"),
          registered.data ? t("admin.botsHere", { count: String(here) }) : "",
        )}
        {card(t("menu.products"), "", products, t("admin.openProducts"))}
      </div>
      <BotUsage core={core} org={org.id} />
    </section>
  );
}
