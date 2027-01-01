import { useHanded } from "../hooks/use-handed";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../ui/tabs";
import { PAGE_TAB, PAGE_TABS } from "../components/page-tabs";
import { ChevronLeftIcon } from "lucide-react";
import { Fragment, useEffect, useRef, useState } from "react";

import { cn } from "../lib/class-names";
import { useLongPress } from "../hooks/use-long-press";
import { openMore } from "./context-menu";
import { useEnv } from "./env";
import type { TeamChange } from "./dialog";
import { Faces } from "./faces";
import { type Kind, KindChoice, ofKind } from "./kinds";
import { TeamMember } from "./member";
import { VacantSeats } from "./seat-row";
import { TeamMenu } from "./menu";
import type { Team } from "./port";
import { rollOf } from "./tree";
import type { Teamwork } from "./use-teams";

// How many of the teams under one are shown before asking for all.
const SUBTEAMS = 4;
const SUB_FACES = 3;
// A member is found by name without asking, above this many.
const FINDS = 10;

// One team: the teams under it and everyone in it or in them.
export function TeamPage({
  work,
  team,
  back,
  open,
  ask,
  show,
  mailed,
}: {
  work: Teamwork;
  team: Team;
  // The team under this one the person comes back from.
  back?: string;
  // Opens a team; none is the teams' first screen.
  open: (team?: Team) => void;
  ask: (change: TeamChange) => void;
  // Opens someone in the list of people or of bots.
  show: (id: string, bot: boolean) => void;
  // A message to this team was just sent.
  mailed: boolean;
}) {
  const { t, menu, giveTask: GiveTask, seats, skills } = useEnv();
  const [chosenTab, setTab] = useHanded<string>(
    `team.tab ${team.id}`,
    "members",
  );
  // A tab put from outside may be one there is none of.
  const tab = chosenTab === "skills" ? "skills" : "members";
  const [skillCount, setSkillCount] = useState<number>();
  // The button a task is being written from.
  const [writing, setWriting] = useState<HTMLElement>();
  const [given, setGiven] = useState(false);
  const [all, setAll] = useState(
    () => work.tree.under(team).findIndex((one) => one.id === back) >= SUBTEAMS,
  );
  // The card that opened this page is gone, so its title takes the focus.
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);
  const [kind, setKind] = useHanded<Kind>(`team.kind ${team}`, "all");
  const [find, setFind] = useHanded(`team.find ${team}`, "");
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
        ofKind(person, kind) &&
        person.name.toLocaleLowerCase().includes(wanted),
    );
  const parent = work.tree.above(team).at(-1);
  // A task from here is for who receives the team's mail, and for the
  // first member where that is not told or may not be given one.
  const candidates = [
    ...(team.contact && held.has(team.contact) ? [team.contact] : []),
    ...held.keys(),
  ];
  const waiting = seats?.of(team) ?? [];
  // The one main button of the skills tab is that of adding a skill.
  const onSkills = !!skills && tab === "skills";
  const empty =
    roll.state === "read" &&
    held.size === 0 &&
    waiting.length === 0 &&
    seats?.failure === undefined;
  const members = (
    <>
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
          <ul className="grid grid-cols-2 gap-3 max-md:grid-cols-1">
            {(all ? under : under.slice(0, SUBTEAMS)).map((one) => (
              <SubteamCard
                key={one.id}
                team={one}
                work={work}
                ask={ask}
                open={open}
              />
            ))}
          </ul>
        </section>
      )}
      <section className={`flex flex-col gap-2 ${empty ? "grow" : ""}`}>
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="flex-1 text-sm font-semibold whitespace-nowrap">
            {roll.state === "read"
              ? t("team.membersCount", { count: String(roll.members.length) })
              : t("team.members")}
          </h2>
          {held.size > FINDS && (
            <Input
              type="search"
              // As tall and as pale as the choice of kinds beside it.
              className="h-7 w-48 rounded-full border-border dark:bg-transparent max-md:h-9"
              value={find}
              onChange={(event) => setFind(event.target.value)}
              placeholder={t("team.findMember")}
              aria-label={t("team.findMember")}
            />
          )}
          {!empty && <KindChoice kind={kind} choose={setKind} />}
          {seats?.add && (
            <Button
              variant="outline"
              size="lg"
              className="px-3 max-md:h-9"
              onClick={() => seats.add?.run(team)}
            >
              {seats.add.label}
            </Button>
          )}
        </div>
        {seats?.failure && (
          <p role="alert" className="text-xs text-danger">
            {seats.failure}
          </p>
        )}
        {roll.state !== "read" && (
          <p
            role={roll.state === "unread" ? "alert" : "status"}
            className="text-xs text-muted-foreground"
          >
            {t(`team.members.${roll.state}`)}
          </p>
        )}
        <ul aria-label={t("team.members")}>
          {rows.map(({ person, at }) => (
            <TeamMember
              key={person.id}
              person={person}
              team={at.name}
              lead={team.contact === person.id}
              actions={[
                {
                  label: t("team.show"),
                  run: () => show(person.id, person.bot),
                },
                {
                  label: t("team.remove", { name: at.name }),
                  run: () => ask({ kind: "remove", team: at, member: person }),
                  denied: !work.may("remove", at),
                },
              ]}
            />
          ))}
        </ul>
        {/* A seat is no person and no bot, so a choice of either or a
            name looked for leaves it out. */}
        {seats && kind === "all" && wanted === "" && (
          <VacantSeats title={seats.vacant(waiting.length)} seats={waiting} />
        )}
        {roll.state === "read" && held.size > 0 && rows.length === 0 && (
          <p className="text-sm text-muted-foreground">{t("team.noneFound")}</p>
        )}
        {empty && (
          <div className="flex min-h-60 grow flex-col items-center justify-center gap-4">
            <p className="text-sm text-muted-foreground">{t("team.empty")}</p>
            {work.may("add", team) && (
              <Button
                variant="outline"
                size="lg"
                onClick={() => ask({ kind: "add", team })}
              >
                {t("team.add.action")}
              </Button>
            )}
          </div>
        )}
      </section>
    </>
  );
  return (
    <div data-team-page className="flex grow flex-col gap-7 max-md:gap-5">
      {/* On a phone the way up is one bar, with the team's menu. */}
      <div
        data-own-bar={menu ? "" : undefined}
        className="-mx-4 -mb-1.5 flex h-13 shrink-0 items-center gap-1.5 border-b pr-1.5 pl-1 md:hidden"
        onContextMenu={openMore}
      >
        <Button
          variant="ghost"
          size="icon"
          className="size-11"
          aria-label={t("team.back", { name: parent?.name ?? t("menu.teams") })}
          onClick={() => open(parent)}
        >
          <ChevronLeftIcon aria-hidden />
        </Button>
        <span className="min-w-0 flex-1 truncate text-base font-semibold">
          {parent?.name ?? t("menu.teams")}
        </span>
        <TeamMenu team={team} work={work} ask={ask} />
      </div>
      <header className="flex flex-col gap-3">
        <Breadcrumb className="max-md:hidden">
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
        {/* A phone's menu is in the bar above, not beside the title. */}
        <div
          onContextMenu={(event) =>
            openMore(event, event.currentTarget.closest("[data-team-page]"))
          }
          className="group/head flex items-start gap-3 max-md:flex-wrap max-md:gap-x-2 max-md:gap-y-4"
        >
          <div className="flex min-w-0 flex-1 flex-col gap-2 max-md:basis-full">
            <h1
              ref={title}
              tabIndex={-1}
              className="screen-title break-words outline-none focus-visible:ring-0 max-md:text-2xl md:leading-8.75"
            >
              {team.name}
            </h1>
            {team.about && (
              <p className="text-sm text-muted-foreground">{team.about}</p>
            )}
          </div>
          {/* The mockup draws no menu here: it shows under the pointer
              and to the keyboard, and a right click opens it. */}
          <div className="opacity-0 group-hover/head:opacity-100 focus-within:opacity-100 has-data-[state=open]:opacity-100 touch:opacity-100 max-md:hidden">
            <TeamMenu team={team} work={work} ask={ask} />
          </div>
          {GiveTask && (
            <Button
              variant="outline"
              size="lg"
              className="h-9 px-3 max-md:h-10 max-md:flex-1"
              disabled={roll.state !== "read"}
              onClick={(event) => {
                setGiven(false);
                setWriting(event.currentTarget);
              }}
            >
              {t("team.task.action")}
            </Button>
          )}
          <Button
            size="lg"
            variant={onSkills ? "outline" : "default"}
            className={cn(
              // As tall on both tabs, so that what is under it stays.
              "h-9 max-md:h-10 max-md:flex-1",
              onSkills
                ? "rounded-row border-edge px-4 font-[550] dark:border-edge"
                : "bg-foreground px-3 text-background hover:bg-foreground/85",
            )}
            onClick={() => ask({ kind: "mail", team })}
          >
            {t("team.mail.action")}
          </Button>
        </div>
      </header>
      {GiveTask && (
        <GiveTask
          key={team.grn}
          candidates={candidates}
          on={writing}
          close={() => setWriting(undefined)}
          given={() => setGiven(true)}
        />
      )}
      {given && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("team.task.given")}
        </p>
      )}
      {mailed && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("team.mail.sent")}
        </p>
      )}
      {skills ? (
        <Tabs
          value={tab}
          onValueChange={(next) => setTab(next)}
          className="-mt-3 gap-6 max-md:gap-4"
        >
          <TabsList variant="line" className={PAGE_TABS}>
            <TabsTrigger value="members" className={PAGE_TAB}>
              {t("team.members")}
              {roll.state === "read" && ` ${roll.members.length}`}
            </TabsTrigger>
            <TabsTrigger value="skills" className={PAGE_TAB}>
              {t("team.skills")}
              {skillCount !== undefined && ` ${skillCount}`}
            </TabsTrigger>
          </TabsList>
          <TabsContent
            value="members"
            className="flex flex-col gap-7 max-md:gap-5"
          >
            {members}
          </TabsContent>
          {/* Kept while hidden, so that the tab has its count. */}
          <TabsContent value="skills" forceMount hidden={tab !== "skills"}>
            {skills(team, setSkillCount)}
          </TabsContent>
        </Tabs>
      ) : (
        members
      )}
    </div>
  );
}

// A team under the one shown. Its ⋯ is out of the way until the card is
// pointed at or reached by keyboard; a finger holds the card instead.
function SubteamCard({
  team,
  work,
  ask,
  open,
}: {
  team: Team;
  work: Teamwork;
  ask: (change: TeamChange) => void;
  open: (team: Team) => void;
}) {
  const { t } = useEnv();
  const press = useLongPress();
  const theirs = rollOf(work.tree.within(team), work.members);
  return (
    <li
      {...press}
      className="group/card relative flex min-h-15 items-center gap-3 rounded-xl border bg-card px-4 py-2 select-none [--status-surface:var(--card)] hover:bg-muted hover:pr-12 has-focus-visible:pr-12 has-aria-expanded:pr-12 touch:pr-4 touch:[-webkit-touch-callout:none]"
    >
      <button
        type="button"
        data-team={team.id}
        className="min-w-0 flex-1 truncate rounded-sm text-left text-sm font-semibold outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:ring-3 focus-visible:ring-ring/50"
        onClick={() => open(team)}
      >
        {team.name}
      </button>
      {theirs.state === "read" ? (
        <Faces work={work} members={theirs.members} most={SUB_FACES} />
      ) : (
        <span className="text-xs text-muted-foreground">
          {t(`team.members.${theirs.state}`)}
        </span>
      )}
      <span className="pointer-events-none absolute right-2 opacity-0 group-hover/card:pointer-events-auto group-hover/card:opacity-100 group-has-focus-visible/card:pointer-events-auto group-has-focus-visible/card:opacity-100 has-aria-expanded:pointer-events-auto has-aria-expanded:opacity-100 touch:group-hover/card:pointer-events-none touch:group-hover/card:opacity-0">
        <TeamMenu team={team} work={work} ask={ask} />
      </span>
    </li>
  );
}
