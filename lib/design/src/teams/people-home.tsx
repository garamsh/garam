import {
  BotIcon,
  ChevronRightIcon,
  LayoutGridIcon,
  ListIcon,
  PlusIcon,
  UserPlusIcon,
  UsersIcon,
} from "lucide-react";
import type { ReactNode } from "react";

import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";

import { type Action, ActionMenu } from "./actions";
import { blocksOf, namedIn } from "./blocks";
import { openMore } from "./context-menu";
import type { TeamChange } from "./dialog";
import { useT } from "./env";
import { BLOCK_FACE, Face, LEAD_FACE } from "./faces";
import type { Home } from "./home";
import { useSays } from "./member";
import { TeamMenu } from "./menu";
import type { Team } from "./port";
import type { Person, Teamwork } from "./use-teams";

// How many faces stand for the teams under a block's.
const UNDER_FACES = 3;

export type HomeView = "blocks" | "list";

// What "People and bots" offers at the end of its title: which view,
// and what can be added.
export function HomeActions({
  home,
  view,
  pick,
  newTeam,
}: {
  home: Home;
  view: HomeView;
  pick: (view: HomeView) => void;
  // Absent where the account may not make one.
  newTeam?: () => void;
}) {
  const { t, newBot, invite } = home;
  const adds = [
    { label: t("home.add.bot"), icon: BotIcon, run: newBot },
    { label: t("home.add.invite"), icon: UserPlusIcon, run: invite },
    { label: t("home.add.team"), icon: UsersIcon, run: newTeam },
  ].flatMap((one) => (one.run ? [{ ...one, run: one.run }] : []));
  return (
    <>
      <fieldset
        aria-label={t("home.view")}
        className="flex shrink-0 gap-0.5 rounded-lg bg-muted p-0.5"
      >
        {(
          [
            ["blocks", LayoutGridIcon],
            ["list", ListIcon],
          ] as const
        ).map(([one, Icon]) => (
          <Button
            key={one}
            variant="ghost"
            size="icon-sm"
            aria-label={t(`home.view.${one}`)}
            title={t(`home.view.${one}`)}
            aria-pressed={view === one}
            className="aria-pressed:bg-background aria-pressed:shadow-sm dark:aria-pressed:bg-foreground/14"
            onClick={() => pick(one)}
          >
            <Icon aria-hidden />
          </Button>
        ))}
      </fieldset>
      {adds.length > 0 && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button size="lg">
              <PlusIcon aria-hidden />
              {t("home.add")}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-auto min-w-44">
            {adds.map((one) => (
              <DropdownMenuItem key={one.label} onSelect={one.run}>
                <one.icon aria-hidden />
                {one.label}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </>
  );
}

export interface Member {
  person: Person;
  open: () => void;
  actions: Action[];
}

// One member of a block or of the list: who, and what they are on,
// or what they say they do. In the list both stand, apart.
export function Row({
  person,
  open,
  actions,
  view,
  badge,
}: Member & { view: HomeView; badge?: string }) {
  const says = useSays()(person);
  const name = person.name || person.id;
  const under = view === "list" ? says : person.doing || says;
  // A list's rows are taller than a block's, and their second line larger.
  const list = view === "list";
  const size = list ? "text-sm" : "text-xs";
  return (
    <li
      onContextMenu={openMore}
      className="group/row flex items-center rounded-[10px] pr-1.5 hover:bg-muted"
    >
      <button
        type="button"
        onClick={open}
        className={`flex min-w-0 flex-1 items-center rounded-[10px] text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50 ${list ? "min-h-15 gap-3.5 px-3" : "min-h-12.5 gap-3 px-2.5"}`}
      >
        <Face person={person} size={BLOCK_FACE} />
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate text-name font-semibold">{name}</span>
            {badge && (
              <span className="shrink-0 rounded-sm border px-1.5 text-caption text-muted-foreground">
                {badge}
              </span>
            )}
          </span>
          <span
            className={`truncate ${size} ${!list && person.doing ? "" : "text-muted-foreground"}`}
          >
            {under}
          </span>
        </span>
        {view === "list" && person.doing && (
          <span className="max-w-1/2 min-w-0 truncate text-sm text-muted-foreground">
            {person.doing}
          </span>
        )}
      </button>
      {actions.length > 0 && (
        <span className="opacity-0 group-hover/row:opacity-100 focus-within:opacity-100 has-[[aria-expanded=true]]:opacity-100">
          <ActionMenu name={name} actions={actions} />
        </span>
      )}
      {/* A list's right column ends in one place, with a ⋯ or without. */}
      {list && actions.length === 0 && (
        <span aria-hidden className="size-7 shrink-0" />
      )}
    </li>
  );
}

// A block's name, how many it holds, its ⋯ and the way into it.
function Title({
  name,
  count,
  open,
  team,
  more,
  view,
}: {
  name: string;
  count?: number;
  open: () => void;
  // The team's ID, which the focus comes back by.
  team?: string;
  more?: ReactNode;
  view: HomeView;
}) {
  // In the list the way in stands beside the name, in a block at its end.
  const blocks = view === "blocks";
  const way = (
    <ChevronRightIcon
      aria-hidden
      className="size-4 shrink-0 text-muted-foreground"
    />
  );
  return (
    <div
      onContextMenu={openMore}
      className={`group/title flex items-center gap-1 ${blocks ? "pr-2 pl-2.5" : ""}`}
    >
      <h2
        className={`flex min-w-0 text-base font-bold ${blocks ? "flex-1" : ""}`}
      >
        <button
          type="button"
          data-team={team}
          onClick={open}
          className="flex min-h-7 min-w-0 flex-1 items-center gap-2 rounded-sm text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          <span className="truncate">{name}</span>
          {count !== undefined && (
            <span className="text-sm font-normal text-muted-foreground tabular-nums">
              {count}
            </span>
          )}
        </button>
      </h2>
      {!blocks && way}
      {more && (
        <span className="opacity-0 group-hover/title:opacity-100 focus-within:opacity-100 has-[[aria-expanded=true]]:opacity-100">
          {more}
        </span>
      )}
      {blocks && way}
    </div>
  );
}

// The account's own bots and the teams with none above, as blocks of
// one size or as one list.
export function PeopleHome({
  work,
  teams,
  home,
  view,
  open,
  ask,
  showMember,
}: {
  work: Teamwork;
  teams: Team[];
  home: Home;
  view: HomeView;
  open: (team: Team) => void;
  ask: (change: TeamChange) => void;
  showMember: (id: string, bot: boolean) => void;
}) {
  const t = useT();
  const blocks = view === "blocks";
  const memberOf = (team: Team, person: Person): Member => ({
    person,
    open: () => showMember(person.id, person.bot),
    actions: [
      { label: t("team.show"), run: () => showMember(person.id, person.bot) },
      {
        label: t("team.remove"),
        destructive: true,
        run: () => ask({ kind: "remove", team, member: person }),
        denied: !work.may("remove", team),
      },
    ],
  });
  return (
    <div className="@container">
      <ul
        aria-label={t("team.list")}
        className={
          blocks
            ? "grid auto-rows-fr grid-cols-1 gap-3.5 @lg:grid-cols-2 @4xl:grid-cols-3"
            : "flex flex-col gap-5"
        }
      >
        {blocksOf(teams, !!home.mine).map((block) => {
          if (block.kind === "mine") {
            const mine = home.mine;
            if (!mine) return null;
            const bots = mine.bots.map(({ person, open }) => ({
              person,
              open,
              actions: [],
            }));
            const name = home.t("home.mine");
            return (
              <Section key="mine" label={name} view={view}>
                <Title
                  view={view}
                  name={name}
                  count={bots.length}
                  open={mine.open}
                />
                <ul className={blocks ? undefined : "-mx-3"}>
                  {(blocks
                    ? namedIn(bots.map(({ person }) => person)).flatMap((one) =>
                        bots.filter((bot) => bot.person === one),
                      )
                    : bots
                  ).map((bot) => (
                    <Row key={bot.person.id} {...bot} view={view} />
                  ))}
                </ul>
              </Section>
            );
          }
          const { team } = block;
          const ids = work.members.get(team.id);
          const members = (ids ?? []).map(work.person);
          const under = work.tree.under(team);
          return (
            <Section key={team.id} label={team.name} view={view}>
              <Title
                view={view}
                name={team.name}
                count={ids?.length}
                team={team.id}
                open={() => open(team)}
                more={<TeamMenu team={team} work={work} ask={ask} />}
              />
              {!ids ? (
                <p className="px-2.5 text-xs text-muted-foreground">
                  {t(`team.members.${ids === null ? "unread" : "reading"}`)}
                </p>
              ) : members.length === 0 ? (
                <p className="px-2.5 text-xs text-muted-foreground">
                  {t("team.empty")}
                </p>
              ) : (
                <ul className={blocks ? undefined : "-mx-3"}>
                  {(blocks ? namedIn(members) : members).map((person) => (
                    <Row
                      key={person.id}
                      {...memberOf(team, person)}
                      view={view}
                    />
                  ))}
                </ul>
              )}
              {blocks && under.length > 0 && (
                <Under work={work} teams={under} open={() => open(team)} />
              )}
            </Section>
          );
        })}
      </ul>
    </div>
  );
}

function Section({
  label,
  view,
  children,
}: {
  label: string;
  view: HomeView;
  children: ReactNode;
}) {
  return (
    <li
      aria-label={label}
      className={
        view === "blocks"
          ? "flex min-h-58 min-w-0 flex-col gap-1.5 rounded-2xl border px-2 pt-3.5 pb-2.5"
          : "flex min-w-0 flex-col gap-1.5"
      }
    >
      {children}
    </li>
  );
}

// The last line of a block whose team has teams under it. It opens the
// team, whose page lists them.
function Under({
  work,
  teams,
  open,
}: {
  work: Teamwork;
  teams: Team[];
  open: () => void;
}) {
  const t = useT();
  const held = [
    ...new Set(teams.flatMap(({ id }) => work.members.get(id) ?? [])),
  ];
  return (
    <button
      type="button"
      onClick={open}
      className="flex min-h-9.5 min-w-0 items-center gap-3 rounded-[10px] px-2.5 text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <span aria-hidden className="flex shrink-0 -space-x-1.5">
        {held.slice(0, UNDER_FACES).map((id) => (
          <Face key={id} person={work.person(id)} size={LEAD_FACE} />
        ))}
      </span>
      <span className="truncate text-xs text-muted-foreground">
        {t("team.under")} {teams.map(({ name }) => name).join(", ")}
      </span>
    </button>
  );
}
