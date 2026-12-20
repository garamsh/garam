import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";
import { PlusIcon, UserPlusIcon } from "lucide-react";
import { useCallback, useMemo } from "react";

import { sentWhen } from "./ChatList";
import { MEMORY, NodeType, TRASH, type CoworkCore } from "./cowork";
import { TYPE_ICONS } from "./CoworkTree";
import { Dot } from "./Dot";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import type { Joined } from "./organization";
import type { Bot, Core } from "./place";
import { RegistrationState } from "./registeredBots";
import { clock, stateOf } from "./state";
import { useRead } from "./useRead";

// How many of the latest pages the home lists.
const RECENT = 5;

// An organization's home (density B): its name and size, what waits
// for the person, its bots and the pages changed last. A part with
// nothing in it is left out whole; with no bot, making one and
// inviting people take the bots' place.
export function OrgHome({
  core,
  org,
  admin,
  bots,
  newBot,
  invite,
  review,
  allBots,
  openNode,
}: {
  core: Core & CoworkCore;
  org: Joined;
  admin: boolean;
  // The bots of this PC, as last read, for how each is doing.
  bots: Bot[];
  newBot: () => void;
  // Opens Admin's members, where people are invited.
  invite: () => void;
  // Opens Admin's requests.
  review: () => void;
  // Opens the organization's Bots.
  allBots: () => void;
  openNode: (id: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  const members = useRead(
    useCallback(() => core.members(org.id), [core, org.id]),
  );
  const registered = useRead(core.registrations);
  const asked = useRead(
    useCallback(
      async () => (admin ? await core.orgRegistrations(org.id) : []),
      [core, org.id, admin],
    ),
  );
  const cowork = useMemo(() => core.coworkSpace(org.id), [core, org.id]);
  const tree = useRead(cowork.tree);

  const ours = (registered.data ?? []).filter(
    (r) =>
      r.organization === org.id && r.state === RegistrationState.StateActive,
  );
  const waiting = (asked.data ?? []).filter((r) => r.state === "requested");
  const recent = (tree.data ?? [])
    .filter(
      (n) =>
        n.type !== NodeType.NodeDrawer &&
        !n.path.startsWith(`${TRASH}/`) &&
        !n.path.startsWith(`${MEMORY}/`),
    )
    .sort((a, b) => b.changedAt.localeCompare(a.changedAt))
    .slice(0, RECENT);
  const now = new Date();
  const read = registered.data !== undefined;

  return (
    <div className="flex flex-col gap-10">
      <header className="flex flex-col gap-1">
        <h1 className="text-3xl font-bold tracking-tight">{org.name}</h1>
        {read && members.data && (
          <p className="text-sm text-muted-foreground">
            {t("orgHome.size", {
              bots: ours.length,
              people: members.data.length,
            })}
          </p>
        )}
      </header>

      {waiting.length > 0 && (
        <Part title={t("orgHome.needsYou")} count={waiting.length}>
          <ul className="divide-y rounded-xl border">
            {waiting.map((r) => (
              <li key={r.slug} className="flex items-center gap-3 px-4 py-3">
                <span className="min-w-0 flex-1 truncate text-sm">
                  {t("orgHome.asksToRegister", {
                    owner: r.ownerName || r.owner,
                    name: r.name,
                  })}
                </span>
                <Button size="sm" variant="outline" onClick={review}>
                  {t("orgHome.review")}
                </Button>
              </li>
            ))}
          </ul>
        </Part>
      )}

      {!read ? (
        <div role="status" aria-busy className="grid grid-cols-3 gap-3">
          <span className="sr-only">{t("orgHome.reading")}</span>
          <Skeleton className="h-18 rounded-xl" />
          <Skeleton className="h-18 rounded-xl" />
          <Skeleton className="h-18 rounded-xl" />
        </div>
      ) : ours.length > 0 ? (
        <Part
          title={t("menu.bots")}
          count={ours.length}
          more={
            <Button variant="ghost" size="sm" onClick={allBots}>
              {t("orgHome.all")}
            </Button>
          }
        >
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] gap-3">
            {ours.map((r) => {
              const bot = bots.find((one) => one.name === r.bot);
              const state =
                bot && stateOf(bot, t, (at) => clock(at, format.time));
              return (
                <li key={r.id}>
                  <button
                    type="button"
                    onClick={allBots}
                    className="flex w-full items-center gap-3 rounded-xl border bg-card p-3 text-left transition-[background-color,box-shadow] hover:bg-muted/40 hover:shadow-sm"
                  >
                    <HubAvatar id={r.bot} size={36} />
                    <span className="flex min-w-0 flex-col">
                      <span className="truncate text-sm font-semibold">
                        {r.name}
                      </span>
                      {state && (
                        <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                          <Dot kind={state.kind} />
                          {t(`state.${state.kind}`)}
                        </span>
                      )}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        </Part>
      ) : (
        <div className="flex flex-wrap gap-2">
          <Button onClick={newBot}>
            <PlusIcon aria-hidden />
            {t("chat.newBot")}
          </Button>
          {admin && (
            <Button variant="outline" onClick={invite}>
              <UserPlusIcon aria-hidden />
              {t("orgHome.invite")}
            </Button>
          )}
        </div>
      )}

      {recent.length > 0 && (
        <Part title={t("orgHome.recent")}>
          <ul className="divide-y rounded-xl border">
            {recent.map((n) => {
              const Icon = TYPE_ICONS[n.type];
              return (
                <li key={n.id}>
                  <button
                    type="button"
                    onClick={() => openNode(n.id)}
                    className="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors first:rounded-t-xl last:rounded-b-xl hover:bg-muted/40"
                  >
                    <span
                      aria-hidden
                      className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground"
                    >
                      <Icon className="size-4" />
                    </span>
                    <span className="min-w-0 flex-1 truncate text-sm">
                      {n.name}
                    </span>
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {[
                        n.editor || n.author,
                        sentWhen(n.changedAt, now, format),
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        </Part>
      )}
    </div>
  );
}

function Part({
  title,
  count,
  more,
  children,
}: {
  title: string;
  count?: number;
  more?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section aria-label={title} className="flex flex-col gap-3">
      <div className="flex h-8 items-center gap-2">
        <h2 className="text-sm font-semibold">{title}</h2>
        {count !== undefined && (
          <span className="text-sm text-muted-foreground">{count}</span>
        )}
        <span className="flex-1" />
        {more}
      </div>
      {children}
    </section>
  );
}
