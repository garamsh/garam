import { StatusMark } from "../components/status-mark";

import { openMore } from "./context-menu";
import { useT } from "./env";
import type { TeamChange } from "./dialog";
import { Faces } from "./faces";
import { TeamMenu } from "./menu";
import type { Team } from "./port";
import { rollOf } from "./tree";
import type { Teamwork } from "./use-teams";

// How much of a team a card shows.
const CARD_FACES = 5;
const CARD_LINES = 2;

// The teams as cards: who is in each, those under it counted, and two
// lines of what they are on. Every card keeps the room of each part,
// filled or not, so that a row's cards are one height and their parts
// start level.
export function TeamDashboard({
  work,
  teams,
  open,
  ask,
}: {
  work: Teamwork;
  teams: Team[];
  open: (team: Team) => void;
  ask: (change: TeamChange) => void;
}) {
  const t = useT();
  return (
    <ul
      aria-label={t("team.list")}
      className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-4"
    >
      {teams.map((team) => {
        const roll = rollOf(work.tree.within(team), work.members);
        const doing =
          roll.state === "read"
            ? roll.members
                .map(work.person)
                .filter((one) => one.doing)
                .slice(0, CARD_LINES)
            : [];
        return (
          <li
            key={team.id}
            onContextMenu={openMore}
            className="relative flex min-w-0 flex-col gap-4 rounded-xl border bg-card p-5 max-md:p-4 [--status-surface:var(--card)]"
          >
            <div className="flex flex-col gap-1">
              <div className="flex items-center gap-2">
                <h2 className="min-w-0 flex-1 truncate text-base font-semibold">
                  <button
                    type="button"
                    data-team={team.id}
                    className="max-w-full truncate after:absolute after:inset-0 after:rounded-xl rounded-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
                    onClick={() => open(team)}
                  >
                    {team.name}
                  </button>
                </h2>
                <span className="relative">
                  <TeamMenu team={team} work={work} ask={ask} />
                </span>
              </div>
              <p className="h-4 truncate text-xs leading-4 text-muted-foreground">
                {team.about}
              </p>
            </div>
            <div className="flex h-8 items-center">
              {roll.state === "read" ? (
                <Faces work={work} members={roll.members} most={CARD_FACES} />
              ) : (
                <p className="text-xs text-muted-foreground">
                  {t(`team.members.${roll.state}`)}
                </p>
              )}
            </div>
            <div className="border-t pt-4 text-sm">
              <ul className="flex min-h-13 flex-col gap-3">
                {doing.map((one) => (
                  <li key={one.id} className="flex h-5 items-center gap-2">
                    {/* Only a bot is ever at work. */}
                    {one.bot ? (
                      <StatusMark
                        kind="bot"
                        status="working"
                        label={t("team.status.working")}
                      />
                    ) : (
                      one.status &&
                      one.status !== "working" && (
                        <StatusMark
                          kind="person"
                          status={one.status}
                          label={t(`team.status.${one.status}`)}
                        />
                      )
                    )}
                    <span className="min-w-0 flex-1 truncate">{one.doing}</span>
                    <span className="max-w-24 truncate text-xs text-muted-foreground">
                      {one.name}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          </li>
        );
      })}
    </ul>
  );
}
