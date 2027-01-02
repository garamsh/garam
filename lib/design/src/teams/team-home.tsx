import { MessageCircleIcon, UsersIcon } from "lucide-react";
import { Fragment, type ReactNode, useEffect, useRef, useState } from "react";

import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "../ui/breadcrumb";
import { Button } from "../ui/button";

import { openMore } from "./context-menu";
import type { TeamChange } from "./dialog";
import { useEnv } from "./env";
import { Face, LEAD_FACE } from "./faces";
import type { Home } from "./home";
import { TeamMenu } from "./menu";
import { Row } from "./people-home";
import type { Team } from "./port";
import { VacantSeats } from "./seat-row";
import type { Teamwork } from "./use-teams";

// How many faces stand for a team under the one shown.
const SUB_FACES = 3;

function Heading({
  title,
  count,
  children,
}: {
  title: string;
  count?: number;
  children?: ReactNode;
}) {
  return (
    <div className="flex min-h-8 flex-wrap items-center gap-2">
      <h2 className="flex flex-1 items-baseline gap-2 text-name font-bold">
        {title}
        {count !== undefined && (
          <span className="text-sm font-normal text-muted-foreground tabular-nums">
            {count}
          </span>
        )}
      </h2>
      {children}
    </div>
  );
}

// One team's page: who is in it, the teams under it and its skills.
export function TeamHome({
  work,
  team,
  home,
  open,
  ask,
  showMember,
  mailed,
}: {
  work: Teamwork;
  team: Team;
  home: Home;
  // Opens a team; none is the teams' first screen.
  open: (team?: Team) => void;
  ask: (change: TeamChange) => void;
  showMember: (id: string, bot: boolean) => void;
  // A message to this team was just sent.
  mailed: boolean;
}) {
  const { t, giveTask: GiveTask, seats, skills } = useEnv();
  // The button a task is being written from.
  const [writing, setWriting] = useState<HTMLElement>();
  const [given, setGiven] = useState(false);
  // The card that opened this page is gone, so its title takes the focus.
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);
  const ids = work.members.get(team.id);
  const under = work.tree.under(team);
  const waiting = seats?.of(team) ?? [];
  // A task from here is for who receives the team's mail, and for the
  // first member where that is not told or may not be given one.
  const candidates = [
    ...(team.contact && ids?.includes(team.contact) ? [team.contact] : []),
    ...(ids ?? []),
  ];
  return (
    <div data-team-page className="flex flex-col">
      <div className="flex min-h-13 shrink-0 flex-wrap items-center gap-2 px-6 max-sm:px-4">
        <Breadcrumb className="min-w-0 flex-1">
          <BreadcrumbList>
            {[undefined, ...work.tree.above(team)].map((one, at) => (
              <Fragment key={one?.id ?? ""}>
                {at > 0 && <BreadcrumbSeparator />}
                <BreadcrumbItem>
                  <BreadcrumbLink asChild>
                    <button type="button" onClick={() => open(one)}>
                      {one?.name ?? t("menu.teams")}
                    </button>
                  </BreadcrumbLink>
                </BreadcrumbItem>
              </Fragment>
            ))}
            <BreadcrumbPage className="sr-only">{team.name}</BreadcrumbPage>
          </BreadcrumbList>
        </Breadcrumb>
        <Button variant="secondary" onClick={() => ask({ kind: "mail", team })}>
          <MessageCircleIcon aria-hidden />
          {home.t("home.message")}
        </Button>
        {GiveTask && (
          <Button
            disabled={!ids}
            onClick={(event) => {
              setGiven(false);
              setWriting(event.currentTarget);
            }}
          >
            {home.t("home.give")}
          </Button>
        )}
        <TeamMenu team={team} work={work} ask={ask} />
      </div>
      {GiveTask && (
        <GiveTask
          key={team.grn}
          candidates={candidates}
          on={writing}
          close={() => setWriting(undefined)}
          given={() => setGiven(true)}
        />
      )}
      <div className="mx-auto flex w-full max-w-220 flex-col gap-6 px-10 pt-7 pb-10 max-sm:px-4">
        <header
          onContextMenu={(event) =>
            openMore(event, event.currentTarget.closest("[data-team-page]"))
          }
          className="flex flex-col gap-1"
        >
          <h1
            ref={title}
            tabIndex={-1}
            className="screen-title break-words outline-none focus-visible:ring-0"
          >
            {team.name}
          </h1>
          {team.about && (
            <p className="text-sm text-muted-foreground">{team.about}</p>
          )}
        </header>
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
        <section className="flex flex-col gap-1.5">
          <Heading title={home.t("home.members")} count={ids?.length}>
            {seats?.add && (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => seats.add?.run(team)}
              >
                {seats.add.label}
              </Button>
            )}
            {work.may("add", team) && (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => ask({ kind: "add", team })}
              >
                {home.t("home.add")}
              </Button>
            )}
          </Heading>
          {seats?.failure && (
            <p role="alert" className="text-xs text-danger">
              {seats.failure}
            </p>
          )}
          {!ids ? (
            <p
              role={ids === null ? "alert" : "status"}
              className="text-xs text-muted-foreground"
            >
              {t(`team.members.${ids === null ? "unread" : "reading"}`)}
            </p>
          ) : ids.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("team.empty")}</p>
          ) : (
            <ul aria-label={home.t("home.members")} className="-mx-2.5">
              {ids.map(work.person).map((person) => (
                <Row
                  key={person.id}
                  view="list"
                  person={person}
                  badge={
                    team.contact === person.id ? t("team.lead") : undefined
                  }
                  open={() => showMember(person.id, person.bot)}
                  actions={[
                    {
                      label: t("team.show"),
                      run: () => showMember(person.id, person.bot),
                    },
                    {
                      label: t("team.remove", { name: team.name }),
                      destructive: true,
                      run: () => ask({ kind: "remove", team, member: person }),
                      denied: !work.may("remove", team),
                    },
                  ]}
                />
              ))}
            </ul>
          )}
          {seats && (
            <VacantSeats title={seats.vacant(waiting.length)} seats={waiting} />
          )}
        </section>
        {under.length > 0 && (
          <section className="flex flex-col gap-1.5">
            <Heading title={t("team.under")} count={under.length} />
            <ul aria-label={t("team.under")} className="-mx-2.5">
              {under.map((one) => {
                const held = work.members.get(one.id) ?? [];
                return (
                  <li
                    key={one.id}
                    onContextMenu={openMore}
                    className="group/row flex items-center rounded-[10px] pr-1.5 hover:bg-muted"
                  >
                    <button
                      type="button"
                      data-team={one.id}
                      onClick={() => open(one)}
                      className="flex min-h-12.5 min-w-0 flex-1 items-center gap-3 rounded-[10px] px-2.5 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
                    >
                      <UsersIcon
                        aria-hidden
                        className="size-4 shrink-0 text-muted-foreground"
                      />
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className="truncate text-name font-semibold">
                          {one.name}
                        </span>
                        <span className="truncate text-xs text-muted-foreground">
                          {held.map((id) => work.person(id).name).join(", ")}
                        </span>
                      </span>
                      <span aria-hidden className="flex shrink-0 -space-x-1.5">
                        {held.slice(0, SUB_FACES).map((id) => (
                          <Face
                            key={id}
                            person={work.person(id)}
                            size={LEAD_FACE}
                          />
                        ))}
                      </span>
                    </button>
                    <span className="opacity-0 group-hover/row:opacity-100 focus-within:opacity-100 has-[[aria-expanded=true]]:opacity-100">
                      <TeamMenu team={one} work={work} ask={ask} />
                    </span>
                  </li>
                );
              })}
            </ul>
          </section>
        )}
        {home.skills ? (
          home.skills(team)
        ) : skills ? (
          <section className="flex flex-col gap-1.5">
            <Heading title={home.t("home.skills")} />
            {skills(team, () => {})}
          </section>
        ) : null}
      </div>
    </div>
  );
}
