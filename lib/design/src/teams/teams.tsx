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
import { useCallback, useEffect, useRef, useState } from "react";

import { Rows } from "../components/rows-loading";
import { ScreenAction, ScreenHead } from "../components/screen-head";
import { useHeld, useHeldScroll } from "../hooks/use-held";
import { type Action, MoreMenu } from "./actions";
import { type Kind, KindChoice, ofKind } from "./kinds";
import { useEnv } from "./env";
import type { Home } from "./home";
import { HomeActions, PeopleHome } from "./people-home";
import type { Team, TeamsPort } from "./port";
import { TeamDashboard } from "./dashboard";
import { TeamHome } from "./team-home";
import { type TeamChange, TeamDialog } from "./dialog";
import { TeamList } from "./list";
import { TeamMember } from "./member";
import { TeamPage } from "./page";
import { VacantSeats } from "./seat-row";
import { rollOf } from "./tree";
import { type Teamwork, useTeams } from "./use-teams";

// The chosen view is filled and has no edge of its own.
const TAB =
  "data-active:shadow-none! dark:data-active:border-transparent dark:data-active:bg-foreground/14";

// What the Teams screen shows: the teams as cards, or a list of the
// teams, the people or the bots.
export type TeamsPart = "dashboard" | "teams" | "people" | "bots";

// The names are found without asking, above this many.
const FINDS = 10;
// No team turned, before any is.
const NONE: ReadonlySet<string> = new Set();

// The organization's Teams screen (ADR-0398).
export function TeamsScreen({
  port,
  org,
  part,
  show,
  showMember,
  at,
  actions,
  home,
  children,
}: {
  port: TeamsPort;
  org: string;
  part: TeamsPart;
  show: (part: TeamsPart) => void;
  // Opens someone in the list of people or of bots.
  showMember: (id: string, bot: boolean) => void;
  // The team that is open and how another is opened, where an app keeps
  // that itself, as one with an address for a team does.
  at?: { team: string | undefined; go: (team?: string) => void };
  // What the ⋯ of the screen's head holds, absent for none.
  actions?: Action[];
  // Draws "People and bots" at the top in place of the cards and the
  // list, `part` "dashboard" as its blocks.
  home?: Home;
  // The list of the people or of the bots, where one is shown.
  children: React.ReactNode;
}) {
  const { t, menu } = useEnv();
  const work = useTeams(port, org);
  const [own, setOwn] = useHeld<string | undefined>(
    { org, screen: "teams", id: "open" },
    undefined,
  );
  const chosen = at ? at.team : own;
  const setChosen = at ? at.go : setOwn;
  const [find, setFind] = useHeld({ org, screen: "teams", id: "find" }, "");
  const [turned, setTurned] = useHeld<ReadonlySet<string>>(
    { org, screen: "teams", id: "turned" },
    NONE,
  );
  const turn = (id: string) =>
    setTurned((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const [change, setChange] = useState<TeamChange>();
  // The team a message was last sent to, said on its page.
  const [mailedTo, setMailedTo] = useState<string>();
  // The card pressed on each screen, by the team it showed, "" at the
  // top, and the one the focus goes back to.
  const pressed = useRef(new Map<string, string>());
  const [back, setBack] = useState<string>();
  const screen = useRef<HTMLDivElement | null>(null);
  const scroll = useHeldScroll({ org, screen: "teams", id: chosen });
  const scrolled = useCallback(
    (box: HTMLDivElement | null) => {
      screen.current = box;
      return scroll(box);
    },
    [scroll],
  );
  const teams = work.teams ?? [];
  const team = chosen ? work.tree.find(chosen) : undefined;
  const ofTeams = part === "dashboard" || part === "teams";
  const wanted = find.trim().toLocaleLowerCase();
  const found = wanted
    ? teams.filter((one) => one.name.toLocaleLowerCase().includes(wanted))
    : work.tree.top;
  const open = (to?: Team) => {
    const returns = !to || (!!team && work.tree.above(team).includes(to));
    setBack(returns ? pressed.current.get(to?.id ?? "") : undefined);
    if (!returns) pressed.current.set(team?.id ?? "", to.id);
    setMailedTo(undefined);
    setChosen(to?.id);
  };
  useEffect(() => {
    if (!back) return;
    [...(screen.current?.querySelectorAll<HTMLElement>("[data-team]") ?? [])]
      .find((one) => one.dataset.team === back)
      ?.focus();
  }, [back]);
  const done = (made: TeamChange) => {
    setChange(undefined);
    // Nothing the screen reads changes with a message.
    if (made.kind === "mail") return setMailedTo(made.team.id);
    if (made.kind === "delete" && made.team.id === chosen) setChosen(undefined);
    work.refresh();
  };
  const view = part === "dashboard" ? "dashboard" : "list";
  const views = (
    <TabsList
      aria-label={t("team.view")}
      className="max-md:order-2 max-md:mx-4 max-md:mt-4 max-md:h-10! max-md:basis-full"
    >
      <TabsTrigger value="dashboard" className={TAB}>
        {t("team.view.dashboard")}
      </TabsTrigger>
      <TabsTrigger value="list" className={TAB}>
        {t("team.view.list")}
      </TabsTrigger>
    </TabsList>
  );
  // Each tab has its panel; only the shown one holds anything.
  const panels = (body: React.ReactNode) =>
    (["dashboard", "list"] as const).map((one) => (
      <TabsContent
        key={one}
        value={one}
        tabIndex={-1}
        className={
          view !== one
            ? undefined
            : ofTeams
              ? "flex shrink-0 grow flex-col gap-6 max-md:[&>header]:-mb-2"
              : "flex min-h-0 flex-col"
        }
      >
        {view === one && body}
      </TabsContent>
    ));
  const tabs = {
    value: view,
    onValueChange: (to: string) =>
      show(to === "dashboard" ? "dashboard" : "teams"),
  };
  if (part === "people" || part === "bots") {
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        <Breadcrumb className="shrink-0 border-b px-6 py-3 max-sm:px-4">
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbLink asChild>
                <button type="button" onClick={() => show("teams")}>
                  {t("menu.teams")}
                </button>
              </BreadcrumbLink>
            </BreadcrumbItem>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              <BreadcrumbPage>{t(`team.kind.${part}`)}</BreadcrumbPage>
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>
        <div className="flex min-h-0 flex-1 flex-col">{children}</div>
      </div>
    );
  }
  const states = (
    <>
      {work.failure && (
        <div className="flex flex-wrap items-center gap-3">
          <p role="alert" className="text-xs text-danger">
            {t("team.readFailed", { reason: work.failure })}
          </p>
          <Button variant="outline" size="sm" onClick={work.refresh}>
            {t("team.retry")}
          </Button>
        </div>
      )}
      {work.peopleUnread && (
        <p role="alert" className="text-xs text-danger">
          {t("team.peopleUnread")}
        </p>
      )}
      {work.botsUnread && (
        <p role="alert" className="text-xs text-danger">
          {t("team.botsUnread")}
        </p>
      )}
    </>
  );
  const finder = teams.length > FINDS && (
    <Input
      type="search"
      className="w-48 max-md:order-3 max-md:mx-4 max-md:mt-4 max-md:basis-full"
      value={find}
      onChange={(event) => setFind(event.target.value)}
      placeholder={t("team.find")}
      aria-label={t("team.find")}
    />
  );
  const dialog = change && (
    <TeamDialog
      port={port}
      org={org}
      work={work}
      change={change}
      close={() => setChange(undefined)}
      done={done}
    />
  );
  const more = actions && (
    <MoreMenu
      label={t("team.actions", { name: t("menu.teams") })}
      actions={actions}
    />
  );
  if (home && team) {
    return (
      <div
        ref={scrolled}
        className="flex min-h-0 flex-1 flex-col overflow-y-auto"
      >
        <div className="flex flex-col gap-2 px-6 empty:hidden max-sm:px-4">
          {states}
        </div>
        <TeamHome
          key={team.id}
          work={work}
          team={team}
          home={home}
          open={open}
          ask={setChange}
          showMember={showMember}
          mailed={mailedTo === team.id}
        />
        {dialog}
      </div>
    );
  }
  if (home) {
    const blocks = view === "dashboard" ? "blocks" : "list";
    return (
      <div
        ref={scrolled}
        className="flex min-h-0 flex-1 flex-col overflow-y-auto"
      >
        {home.header(
          <>
            {finder}
            <HomeActions
              home={home}
              view={blocks}
              pick={(to) => show(to === "blocks" ? "dashboard" : "teams")}
              newTeam={
                work.teams && work.may("create")
                  ? () => setChange({ kind: "create", parent: "" })
                  : undefined
              }
            />
            {more}
          </>,
        )}
        <div className="flex flex-col gap-6 px-6 pt-4 pb-7 max-sm:px-4">
          {states}
          {!work.teams ? (
            !work.failure && <Rows label={t("team.reading")} />
          ) : (
            <>
              {wanted && found.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  {t("team.noneFound")}
                </p>
              ) : (
                <PeopleHome
                  work={work}
                  teams={found}
                  home={home}
                  view={blocks}
                  open={open}
                  ask={setChange}
                  showMember={showMember}
                />
              )}
              {!wanted && <Unassigned work={work} show={showMember} />}
            </>
          )}
          {dialog}
        </div>
      </div>
    );
  }
  return (
    <Tabs
      {...tabs}
      ref={scrolled}
      className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-4 pb-7 max-md:gap-4 md:px-10 md:pt-7"
    >
      {panels(
        <>
          {!team && (
            <ScreenHead
              title={t("menu.teams")}
              count={work.teams && work.tree.top.length}
              lead={menu}
            >
              {finder}
              {views}
              {work.teams && work.may("create") && (
                <ScreenAction
                  onClick={() => setChange({ kind: "create", parent: "" })}
                >
                  {t("team.create.new")}
                </ScreenAction>
              )}
              {more}
            </ScreenHead>
          )}
          {states}
          {!work.teams ? (
            !work.failure && <Rows label={t("team.reading")} />
          ) : teams.length === 0 ? (
            <>
              {/* The people and bots no team holds. */}
              <Unassigned work={work} show={showMember} />
            </>
          ) : team ? (
            <TeamPage
              key={team.id}
              work={work}
              team={team}
              back={back}
              open={open}
              ask={setChange}
              show={showMember}
              mailed={mailedTo === team.id}
            />
          ) : (
            <>
              {found.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  {t("team.noneFound")}
                </p>
              ) : part === "dashboard" ? (
                <TeamDashboard
                  work={work}
                  teams={found}
                  open={open}
                  ask={setChange}
                />
              ) : (
                <TeamList
                  work={work}
                  teams={found}
                  flat={!!wanted}
                  turned={turned}
                  turn={turn}
                  open={open}
                  ask={setChange}
                />
              )}
              {!wanted && <Unassigned work={work} show={showMember} />}
            </>
          )}
          {dialog}
        </>,
      )}
    </Tabs>
  );
}

// The people and bots no team holds, known only once every team's
// members are read.
function Unassigned({
  work,
  show,
}: {
  work: Teamwork;
  show: (id: string, bot: boolean) => void;
}) {
  const { t, seats } = useEnv();
  const [kind, setKind] = useState<Kind>("all");
  const vacant = seats?.loose ?? [];
  const roll = rollOf(work.teams ?? [], work.members);
  const held = new Set(roll.state === "read" ? roll.members : []);
  const rest =
    roll.state === "read"
      ? [...work.people.values()].filter((one) => !held.has(one.id))
      : [];
  if (roll.state === "read" && rest.length === 0 && vacant.length === 0)
    return null;
  return (
    <section aria-label={t("team.unassigned")} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="flex-1 text-sm font-semibold whitespace-nowrap">
          {t("team.unassigned")}
          {roll.state === "read" &&
            !work.botsUnread &&
            !work.peopleUnread &&
            ` ${rest.length}`}
        </h2>
        <KindChoice kind={kind} choose={setKind} />
      </div>
      {roll.state !== "read" && (
        <p
          role={roll.state === "unread" ? "alert" : "status"}
          className="text-xs text-muted-foreground"
        >
          {t(`team.unassigned.${roll.state}`)}
        </p>
      )}
      <ul>
        {rest
          .filter((one) => ofKind(one, kind))
          .map((person) => (
            <TeamMember
              key={person.id}
              person={person}
              actions={[
                {
                  label: t("team.show"),
                  run: () => show(person.id, person.bot),
                },
              ]}
            />
          ))}
      </ul>
      {seats && kind === "all" && (
        <VacantSeats title={seats.vacant(vacant.length)} seats={vacant} />
      )}
    </section>
  );
}
