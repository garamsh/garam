import type { Team } from "./port";

// How many teams' members are asked for at once.
const AT_ONCE = 8;

// The members of each team, one read each: a team that did not answer
// is null, and leaves the others as they answered. `found` is told
// each answer as it comes; `stale` stops further reads.
export async function readMembers(
  teams: readonly Team[],
  read: (team: string) => Promise<string[]>,
  found: (team: string, members: string[] | null) => void,
  stale: () => boolean,
) {
  let next = 0;
  const worker = async () => {
    while (next < teams.length && !stale()) {
      const { id } = teams[next++];
      const members = await read(id).catch(() => null);
      if (!stale()) found(id, members);
    }
  };
  await Promise.all(
    Array.from({ length: Math.min(AT_ONCE, teams.length) }, worker),
  );
}

export interface TeamTree {
  // The teams under none that is read.
  top: Team[];
  under: (team: Team) => Team[];
  // The teams above one, the topmost first.
  above: (team: Team) => Team[];
  find: (id: string) => Team | undefined;
  // A team and every team beneath it.
  within: (team: Team) => Team[];
}

export function teamTree(teams: readonly Team[]): TeamTree {
  const byGrn = new Map(teams.map((one) => [one.grn, one]));
  // Whether the parents of a team lead back to it.
  const loops = (team: Team) => {
    const seen = new Set<Team>();
    let at = byGrn.get(team.parent);
    while (at && at !== team && !seen.has(at)) {
      seen.add(at);
      at = byGrn.get(at.parent);
    }
    return at === team;
  };
  // A parent the account may not read is not given. A team in a loop is
  // drawn at the top, where it can be opened and moved out of it.
  const parents = new Map(
    teams.map((one) => [one, loops(one) ? undefined : byGrn.get(one.parent)]),
  );
  const children = new Map<Team, Team[]>();
  const top: Team[] = [];
  for (const [one, parent] of parents) {
    if (!parent) top.push(one);
    else children.set(parent, [...(children.get(parent) ?? []), one]);
  }
  const under = (team: Team) => children.get(team) ?? [];
  const within = (team: Team) => {
    const all = [team];
    for (const one of all) all.push(...under(one));
    return all;
  };
  const above = (team: Team) => {
    const all: Team[] = [];
    for (let at = parents.get(team); at; at = parents.get(at)) all.unshift(at);
    return all;
  };
  return {
    top,
    under,
    above,
    within,
    find: (id) => teams.find((one) => one.id === id),
  };
}

// Who is in a team or any team beneath it, and whether that is known:
// "reading" until each of them answered, "unread" where one did not.
export type Roll =
  | { state: "reading" }
  | { state: "unread" }
  | { state: "read"; members: string[] };

export function rollOf(
  teams: readonly Team[],
  members: ReadonlyMap<string, string[] | null>,
): Roll {
  const all = new Set<string>();
  let reading = false;
  for (const { id } of teams) {
    const found = members.get(id);
    if (found === null) return { state: "unread" };
    if (found === undefined) reading = true;
    else for (const one of found) all.add(one);
  }
  return reading ? { state: "reading" } : { state: "read", members: [...all] };
}
