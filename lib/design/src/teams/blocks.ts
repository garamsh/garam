import type { Team } from "./port";
import type { Person } from "./use-teams";

// How many of its members a block names.
export const BLOCK_ROWS = 3;

// One block of "People and bots": the account's own bots, or a team
// with none above it.
export type Block = { kind: "mine" } | { kind: "team"; team: Team };

// The blocks in the order the block view and the list draw them. This
// is the one place that decides it.
export const blocksOf = (top: readonly Team[], mine: boolean): Block[] => [
  ...(mine ? [{ kind: "mine" } as const] : []),
  ...top.map((team) => ({ kind: "team", team }) as const),
];

// The members a block names: those at work first, otherwise as the
// team holds them.
export const namedIn = (members: readonly Person[]): Person[] =>
  [...members]
    .sort(
      (a, b) => Number(b.status === "working") - Number(a.status === "working"),
    )
    .slice(0, BLOCK_ROWS);
