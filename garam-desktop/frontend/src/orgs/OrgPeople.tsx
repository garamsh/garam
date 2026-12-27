import { Button } from "@garam/design/ui/button";
import { useHeld, useHeldScroll } from "@garam/design/hooks/use-held";
import { useCallback, useEffect } from "react";

import { declaredAI, useAIWords } from "../bots/botAI";
import { ChatButton, PlaceTag } from "../bots/BotProfile";
import { useFormat, useT } from "../i18n";
import { InColumn } from "../menu/ListColumn";
import { Membership } from "./Membership";
import type { Word } from "../messages.en";
import { OrgHere } from "./OrgHere";
import type { Joined } from "../core/organization";
import type { Core } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { useRead } from "../lib/useRead";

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
  opened,
  onOpened,
  chat,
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
  // A member to show, as the search found them: a new object each time.
  opened?: { id: string };
  onOpened?: () => void;
  // Opens the chat with a bot in Chat (ADR-0365).
  chat: (bot: string) => void;
}) {
  const t = useT();
  const { date } = useFormat();
  const words = useAIWords(core);
  const { data, failure } = useRead(
    useCallback(() => core.members(org.id), [core, org.id]),
  );
  // The invitations that wait, which only an administrator may read.
  const invites = useRead(
    useCallback(
      async () => (admin ? await core.orgInvitations(org.id) : []),
      [core, org.id, admin],
    ),
  );
  const scrolled = useHeldScroll({ org: org.id, screen: "people" });
  const [selected, setSelected] = useHeld<string | undefined>(
    { org: org.id, screen: "people", id: "open" },
    undefined,
  );
  useEffect(() => {
    if (!opened) return;
    setSelected(opened.id);
    onOpened?.();
  }, [opened, onOpened]);
  const [filter, setFilter] = useHeld<"all" | "people" | "bots">(
    { org: org.id, screen: "people", id: "filter" },
    "all",
  );
  // The bots of this organization that work on this PC; the bots of
  // other people are not listed by any route the app can read.
  const registered = useRead(core.registrations);
  const bots = (registered.data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state === RegistrationState.StateActive,
  );
  // What this PC says of its own bots now: a registration holds what
  // the organization was last told, by whichever PC holds the bot.
  const own = useRead(core.listBots);
  // The bots the organization placed on its clusters (ADR-0303),
  // listed with the bots of this PC and not apart (ADR-0365).
  const placed = useRead(
    useCallback(() => core.chatBots(org.id), [core, org.id]),
  );
  const people = filter === "bots" ? [] : (data ?? []);
  const shownBots = filter === "people" ? [] : bots;
  const shownPlaced = filter === "people" ? [] : (placed.data ?? []);
  const chosen = people.find((m) => m.id === selected);
  const chosenBot = shownBots.find((r) => r.id === selected);
  const ownBot = own.data?.bots?.find((b) => b.name === chosenBot?.bot);
  const chosenPlaced = shownPlaced.find((b) => b.grn === selected);
  const shown = chosen ?? chosenBot ?? chosenPlaced;
  return (
    <div className="flex min-h-0 flex-1">
      <InColumn pane="flex w-60 shrink-0 flex-col overflow-y-auto border-r p-2">
        <nav
          aria-label={t("orgPeople.list", { name: org.name })}
          className="flex shrink-0 flex-col gap-0.5"
        >
          <button
            type="button"
            onClick={() => setSelected(undefined)}
            aria-current={!shown || undefined}
            className={`min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${shown ? "" : "bg-sidebar-accent font-medium"}`}
          >
            {t("orgPeople.mine")}
          </button>
          <div
            role="group"
            aria-label={t("orgPeople.filter")}
            className="flex gap-1 px-1 py-1"
          >
            {(["all", "people", "bots"] as const).map((one) => (
              <Button
                key={one}
                type="button"
                size="sm"
                variant={filter === one ? "secondary" : "ghost"}
                aria-pressed={filter === one}
                onClick={() => setFilter(one)}
              >
                {t(`orgPeople.filter.${one}` as const)}
              </Button>
            ))}
          </div>
          <ul className="flex flex-col gap-0.5">
            {people.map((m) => (
              <li key={m.id}>
                <button
                  type="button"
                  onClick={() => setSelected(m.id)}
                  aria-current={m.id === chosen?.id || undefined}
                  className={`flex w-full items-center gap-2 min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${m.id === chosen?.id ? "bg-sidebar-accent font-medium" : ""}`}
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
            {shownBots.map((r) => (
              <li key={r.id}>
                <button
                  type="button"
                  onClick={() => setSelected(r.id)}
                  aria-current={r.id === chosenBot?.id || undefined}
                  className={`flex w-full items-center gap-2 min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${r.id === chosenBot?.id ? "bg-sidebar-accent font-medium" : ""}`}
                >
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {r.name}
                  </span>
                  <span className="rounded-full border px-2 text-xs text-muted-foreground">
                    {t("orgPeople.bot")}
                  </span>
                </button>
              </li>
            ))}
            {shownPlaced.map((b) => (
              <li key={b.grn}>
                <button
                  type="button"
                  onClick={() => setSelected(b.grn)}
                  aria-current={b.grn === chosenPlaced?.grn || undefined}
                  className={`flex w-full items-center gap-2 min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${b.grn === chosenPlaced?.grn ? "bg-sidebar-accent font-medium" : ""}`}
                >
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {b.name}
                  </span>
                  <span className="rounded-full border px-2 text-xs text-muted-foreground">
                    {t("orgPeople.bot")}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {admin && (
            <Button
              variant="ghost"
              size="sm"
              className="mt-2 self-start"
              onClick={manage}
            >
              {t("orgPeople.manage")}
            </Button>
          )}
          {admin && !!invites.data?.length && (
            <Button
              variant="ghost"
              size="sm"
              className="self-start"
              onClick={manage}
            >
              {t("orgPeople.invitesWaiting", {
                count: String(invites.data.length),
              })}
            </Button>
          )}
        </nav>
      </InColumn>
      <div
        ref={scrolled}
        className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-6"
      >
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {t("orgPeople.readFailed", { reason: failure })}
          </p>
        )}
        {chosenPlaced ? (
          <section className="flex max-w-xl flex-col gap-3">
            <h1 className="text-xl font-bold">{chosenPlaced.name}</h1>
            <dl className="divide-y rounded-xl border bg-card text-sm">
              <div className="flex justify-between gap-3 px-4 py-3">
                <dt className="font-semibold">{t("bots.ai")}</dt>
                <dd>{words(chosenPlaced.ai)}</dd>
              </div>
              <div className="flex items-center justify-between gap-3 px-4 py-3">
                <dt className="font-semibold">{t("bots.where")}</dt>
                <dd>
                  <PlaceTag where={chosenPlaced.instanceName} />
                </dd>
              </div>
            </dl>
            <div>
              <ChatButton chat={() => chat(chosenPlaced.grn)} />
            </div>
          </section>
        ) : chosenBot ? (
          <section className="flex max-w-xl flex-col gap-3">
            <h1 className="text-xl font-bold">{chosenBot.name}</h1>
            <dl className="divide-y rounded-xl border bg-card text-sm">
              <div className="flex justify-between gap-3 px-4 py-3">
                <dt className="font-semibold">{t("bots.ai")}</dt>
                <dd>
                  {!own.data && !own.failure
                    ? ""
                    : words(ownBot ? declaredAI(ownBot) : chosenBot.ai)}
                </dd>
              </div>
              {ownBot && (
                <div className="flex justify-between gap-3 px-4 py-3">
                  <dt className="font-semibold">{t("orgBots.isolation")}</dt>
                  <dd>
                    {chosenBot.isolation === "isolated"
                      ? t("orgBots.isolated")
                      : t("orgBots.onThisPc")}
                  </dd>
                </div>
              )}
            </dl>
          </section>
        ) : chosen ? (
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
