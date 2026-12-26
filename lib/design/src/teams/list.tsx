import { Button } from "../ui/button";
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";

import { openMore } from "./context-menu";
import { useT } from "./env";
import type { TeamChange } from "./dialog";
import { Face, Faces, LEAD_FACE } from "./faces";
import { TeamMenu } from "./menu";
import type { Team } from "./port";
import { rollOf } from "./tree";
import type { Teamwork } from "./use-teams";

const LIST_FACES = 5;
// A tree this small starts with its top level open; a bigger one, which
// would run long, starts folded.
const OPEN_ALL = 20;
// The indent of each level, as far as the list draws one.
const INDENT = ["", "pl-6", "pl-12", "pl-18", "pl-24"];
// A narrow list has no column for who receives the team's mail, and in
// the narrowest the members give up width first: a team keeps its name.
const COLUMNS =
  "grid grid-cols-[minmax(0,1fr)_minmax(0,9.5rem)_auto] items-center gap-4 px-2 @lg:grid-cols-[minmax(0,1fr)_minmax(0,16.5rem)_auto] @2xl:grid-cols-[minmax(0,1fr)_minmax(0,11rem)_minmax(0,16.5rem)_auto]";

// The teams as a tree. `flat` lists just the ones given, as a search
// finds them.
export function TeamList({
  work,
  teams,
  flat,
  turned,
  turn,
  open,
  ask,
}: {
  work: Teamwork;
  teams: Team[];
  flat: boolean;
  // The teams folded or unfolded against how the tree starts, held by
  // the screen so they are as left when the person comes back.
  turned: ReadonlySet<string>;
  turn: (team: string) => void;
  open: (team: Team) => void;
  ask: (change: TeamChange) => void;
}) {
  const t = useT();
  const whole = (work.teams?.length ?? 0) <= OPEN_ALL;
  const rows: { team: Team; depth: number; folds?: boolean }[] = [];
  const walk = (list: Team[], depth: number) => {
    for (const team of list) {
      const under = flat ? [] : work.tree.under(team);
      const shown = (whole && depth === 0) !== turned.has(team.id);
      rows.push({ team, depth, folds: under.length ? shown : undefined });
      if (shown) walk(under, depth + 1);
    }
  };
  walk(teams, 0);
  return (
    <div className="@container">
      <div
        aria-hidden
        className={`${COLUMNS} min-h-9 text-xs text-muted-foreground max-md:hidden`}
      >
        <span className="pl-8">{t("team.name")}</span>
        <span className="@max-2xl:hidden">{t("team.lead")}</span>
        <span>{t("team.members")}</span>
        <span className="size-7" />
      </div>
      <ul aria-label={t("team.list")}>
        {rows.map(({ team, depth, folds }) => {
          const roll = rollOf(work.tree.within(team), work.members);
          const lead = work.people.get(team.contact ?? "");
          return (
            <li
              key={team.id}
              onContextMenu={openMore}
              // A phone lists each team by its name and how many it has.
              className={`${COLUMNS} border-t max-md:flex max-md:min-h-13 ${team.about ? "min-h-15" : "min-h-11"}`}
            >
              <div
                className={`flex min-w-0 items-center gap-1 touch:gap-2 ${INDENT[Math.min(depth, INDENT.length - 1)]}`}
              >
                {folds === undefined ? (
                  <span className="size-7 shrink-0" />
                ) : (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-expanded={folds}
                    aria-label={t("team.fold", { name: team.name })}
                    onClick={() => turn(team.id)}
                  >
                    {folds ? (
                      <ChevronDownIcon aria-hidden />
                    ) : (
                      <ChevronRightIcon aria-hidden />
                    )}
                  </Button>
                )}
                <span className="flex min-w-0 flex-col max-md:flex-1">
                  <button
                    type="button"
                    data-team={team.id}
                    className="truncate text-left text-sm font-semibold hover:underline rounded-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
                    onClick={() => open(team)}
                  >
                    {team.name}
                  </button>
                  {team.about && (
                    <span className="truncate text-xs text-muted-foreground max-md:hidden">
                      {team.about}
                    </span>
                  )}
                </span>
              </div>
              <span className="flex min-w-0 items-center gap-2 text-sm @max-2xl:hidden">
                {lead && (
                  <>
                    <Face person={lead} size={LEAD_FACE} />
                    <span className="truncate">{lead.name}</span>
                  </>
                )}
              </span>
              {roll.state === "read" ? (
                <>
                  <span className="min-w-0 max-md:hidden">
                    <Faces
                      work={work}
                      members={roll.members}
                      most={LIST_FACES}
                    />
                  </span>
                  <span className="text-sm text-muted-foreground tabular-nums max-md:ml-auto md:hidden">
                    {roll.members.length}
                  </span>
                </>
              ) : (
                <span className="text-xs text-muted-foreground">
                  {t(`team.members.${roll.state}`)}
                </span>
              )}
              <span className="max-md:hidden">
                <TeamMenu team={team} work={work} ask={ask} />
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
