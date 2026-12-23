import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "../ui/breadcrumb";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Fragment, useEffect, useRef, useState } from "react";

import { openMore } from "./context-menu";
import { useEnv } from "./env";
import type { TeamsPort } from "./port";
import type { TeamChange } from "./dialog";
import { Faces } from "./faces";
import { TeamMember } from "./member";
import { TeamMenu } from "./menu";
import type { Team } from "./port";
import { rollOf } from "./tree";
import type { Teamwork } from "./use-teams";

// How many of the teams under one are shown before asking for all.
const SUBTEAMS = 4;
const SUB_FACES = 3;
const KINDS = ["all", "people", "bots"] as const;

// One team: the teams under it and everyone in it or in them.
export function TeamPage({
  port,
  org,
  work,
  team,
  back,
  open,
  ask,
  show,
}: {
  port: TeamsPort;
  org: string;
  work: Teamwork;
  team: Team;
  // The team under this one the person comes back from.
  back?: string;
  // Opens a team; none is the teams' first screen.
  open: (team?: Team) => void;
  ask: (change: TeamChange) => void;
  // Opens someone in the list of people or of bots.
  show: (id: string, bot: boolean) => void;
}) {
  const { t, why } = useEnv();
  const [all, setAll] = useState(
    () => work.tree.under(team).findIndex((one) => one.id === back) >= SUBTEAMS,
  );
  // The card that opened this page is gone, so its title takes the focus.
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);
  const [kind, setKind] = useState<(typeof KINDS)[number]>("all");
  const [find, setFind] = useState("");
  const [failure, setFailure] = useState<string>();
  const under = work.tree.under(team);
  const within = work.tree.within(team);
  const roll = rollOf(within, work.members);
  // Each member by the team nearest the one shown that holds them.
  const held = new Map<string, Team>();
  for (const one of within)
    for (const id of work.members.get(one.id) ?? [])
      if (!held.has(id)) held.set(id, one);
  const wanted = find.trim().toLocaleLowerCase();
  const rows = [...held]
    .map(([id, at]) => ({ person: work.person(id), at }))
    .filter(
      ({ person }) =>
        (kind === "all" || person.bot === (kind === "bots")) &&
        person.name.toLocaleLowerCase().includes(wanted),
    );
  const remove = (from: Team, id: string) => {
    setFailure(undefined);
    port
      .removeTeamMember(org, from.id, id)
      .then(work.refresh, (error) =>
        setFailure(t("team.changeFailed", { reason: why(error) })),
      );
  };
  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <Breadcrumb>
          <BreadcrumbList>
            {[undefined, ...work.tree.above(team)].map((one) => (
              <Fragment key={one?.id ?? ""}>
                <BreadcrumbItem>
                  <BreadcrumbLink asChild>
                    <button type="button" onClick={() => open(one)}>
                      {one?.name ?? t("menu.teams")}
                    </button>
                  </BreadcrumbLink>
                </BreadcrumbItem>
                <BreadcrumbSeparator />
              </Fragment>
            ))}
            <BreadcrumbItem>
              <BreadcrumbPage>{team.name}</BreadcrumbPage>
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>
        <div className="flex items-start gap-3" onContextMenu={openMore}>
          <h1
            ref={title}
            tabIndex={-1}
            className="screen-title min-w-0 flex-1 break-words outline-none focus-visible:ring-0"
          >
            {team.name}
          </h1>
          <Button variant="outline" onClick={() => ask({ kind: "add", team })}>
            {t("team.add.action")}
          </Button>
          <TeamMenu team={team} ask={ask} />
        </div>
      </header>
      {under.length > 0 && (
        <section className="flex flex-col gap-2">
          <div className="flex items-center gap-2">
            <h2 className="flex-1 text-sm font-semibold">{t("team.under")}</h2>
            {under.length > SUBTEAMS && (
              <Button variant="ghost" size="sm" onClick={() => setAll(!all)}>
                {t(all ? "team.under.fewer" : "team.under.all")}
              </Button>
            )}
          </div>
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-3">
            {(all ? under : under.slice(0, SUBTEAMS)).map((one) => {
              const theirs = rollOf(work.tree.within(one), work.members);
              return (
                <li key={one.id}>
                  <button
                    type="button"
                    data-team={one.id}
                    className="flex min-h-14 w-full items-center gap-3 rounded-xl border bg-card px-4 py-2 text-left [--status-surface:var(--card)] hover:bg-muted"
                    onClick={() => open(one)}
                  >
                    <span className="min-w-0 flex-1 truncate text-sm font-semibold">
                      {one.name}
                    </span>
                    {theirs.state === "read" ? (
                      <Faces
                        work={work}
                        members={theirs.members}
                        most={SUB_FACES}
                      />
                    ) : (
                      <span className="text-xs text-muted-foreground">
                        {t(`team.members.${theirs.state}`)}
                      </span>
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
        </section>
      )}
      <section className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="flex-1 text-sm font-semibold whitespace-nowrap">
            {roll.state === "read"
              ? t("team.membersCount", { count: String(roll.members.length) })
              : t("team.members")}
          </h2>
          <Input
            type="search"
            className="w-48"
            value={find}
            onChange={(event) => setFind(event.target.value)}
            placeholder={t("team.findMember")}
            aria-label={t("team.findMember")}
          />
          <div role="group" aria-label={t("team.kind")} className="flex gap-1">
            {KINDS.map((one) => (
              <Button
                key={one}
                size="sm"
                variant={kind === one ? "secondary" : "outline"}
                className="rounded-full"
                aria-pressed={kind === one}
                onClick={() => setKind(one)}
              >
                {t(`team.kind.${one}`)}
              </Button>
            ))}
          </div>
        </div>
        {roll.state !== "read" && (
          <p
            role={roll.state === "unread" ? "alert" : "status"}
            className="text-xs text-muted-foreground"
          >
            {t(`team.members.${roll.state}`)}
          </p>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <ul aria-label={t("team.members")}>
          {rows.map(({ person, at }) => (
            <TeamMember
              key={person.id}
              person={person}
              team={at.name}
              actions={[
                {
                  label: t("team.show"),
                  run: () => show(person.id, person.bot),
                },
                {
                  label: t("team.remove", { name: at.name }),
                  run: () => remove(at, person.id),
                },
              ]}
            />
          ))}
        </ul>
        {roll.state === "read" && rows.length === 0 && (
          <p className="text-sm text-muted-foreground">
            {t(held.size ? "team.noneFound" : "team.empty")}
          </p>
        )}
      </section>
    </div>
  );
}
