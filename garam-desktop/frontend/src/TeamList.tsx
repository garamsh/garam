import { Button } from "@garam/design/ui/button";
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import { useState } from "react";

import { useT } from "./i18n";
import type { TeamChange } from "./TeamDialog";
import { Faces } from "./TeamFaces";
import { TeamMenu } from "./TeamMenu";
import { DEPTH, rollOf, type Team } from "./teams";
import type { Teamwork } from "./useTeams";

const LIST_FACES = 3;
// A tree this small opens whole; a bigger one opens team by team.
const OPEN_ALL = 20;
// The indent of each level, as far as the list draws one.
const INDENT = ["", "pl-6", "pl-12", "pl-18", "pl-24"];
const COLUMNS =
  "grid grid-cols-[minmax(0,1fr)_minmax(0,16rem)_auto] items-center gap-4 px-2";

// The teams as a tree. `flat` lists just the ones given, as a search
// finds them.
export function TeamList({
  work,
  teams,
  flat,
  open,
  ask,
}: {
  work: Teamwork;
  teams: Team[];
  flat: boolean;
  open: (team: Team) => void;
  ask: (change: TeamChange) => void;
}) {
  const t = useT();
  const whole = (work.teams?.length ?? 0) <= OPEN_ALL;
  // The teams folded or unfolded against how the tree opens.
  const [turned, setTurned] = useState<ReadonlySet<string>>(new Set());
  const rows: { team: Team; depth: number; folds?: boolean }[] = [];
  const walk = (list: Team[], depth: number) => {
    for (const team of list) {
      const under = flat ? [] : work.tree.under(team);
      const shown = whole !== turned.has(team.id);
      rows.push({ team, depth, folds: under.length ? shown : undefined });
      // A tree that loops stops at the depth the list draws.
      if (shown && depth < DEPTH - 1) walk(under, depth + 1);
    }
  };
  walk(teams, 0);
  const fold = (id: string) =>
    setTurned((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  return (
    <div>
      <div
        aria-hidden
        className={`${COLUMNS} py-2 text-xs text-muted-foreground`}
      >
        <span className="pl-8">{t("team.name")}</span>
        <span>{t("team.members")}</span>
        <span className="size-7" />
      </div>
      <ul aria-label={t("team.list")}>
        {rows.map(({ team, depth, folds }) => {
          const roll = rollOf(work.tree.within(team), work.members);
          return (
            <li key={team.id} className={`${COLUMNS} min-h-14 border-t`}>
              <div
                className={`flex min-w-0 items-center gap-1 ${INDENT[depth]}`}
              >
                {folds === undefined ? (
                  <span className="size-7 shrink-0" />
                ) : (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-expanded={folds}
                    aria-label={t("team.fold", { name: team.name })}
                    onClick={() => fold(team.id)}
                  >
                    {folds ? (
                      <ChevronDownIcon aria-hidden />
                    ) : (
                      <ChevronRightIcon aria-hidden />
                    )}
                  </Button>
                )}
                <button
                  type="button"
                  className="min-w-0 truncate text-left text-sm font-semibold hover:underline"
                  onClick={() => open(team)}
                >
                  {team.name}
                </button>
              </div>
              {roll.state === "read" ? (
                <Faces work={work} members={roll.members} most={LIST_FACES} />
              ) : (
                <span className="text-xs text-muted-foreground">
                  {t(`team.members.${roll.state}`)}
                </span>
              )}
              <TeamMenu team={team} ask={ask} />
            </li>
          );
        })}
      </ul>
    </div>
  );
}
