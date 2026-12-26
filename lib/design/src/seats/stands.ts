// Where a seat stands and what may be done with it from there, the same
// wherever a seat is listed.
import type { SeatsEnv } from "./env";
import type { Seat } from "./port";
import type { SeatStepOf } from "./steps";
import type { Word } from "./words";

// Where a seat stands, in the words of the app.
export function stateOf(t: SeatsEnv["t"], seat: Seat) {
  const { bot, request } = seat;
  if (seat.state === "filled" && bot)
    return t("seat.state.filled", { bot: bot.name, owner: bot.owner });
  return seat.state === "asked" || seat.state === "applied"
    ? t(`seat.state.${seat.state}`, { member: request?.member ?? "" })
    : t("seat.state.open");
}

// What else is to be known of it, each on its own.
export function notesOf(t: SeatsEnv["t"], seat: Seat) {
  const { bot, waiting } = seat;
  return [
    bot?.declinedVersion !== undefined && t("seat.declined"),
    seat.teamsApart.length > 0 &&
      t("seat.teamsApart", { teams: seat.teamsApart.join(", ") }),
    seat.state !== "filled" &&
      waiting &&
      waiting.tasks + waiting.messages > 0 &&
      t("seat.waits", {
        tasks: String(waiting.tasks),
        messages: String(waiting.messages),
      }),
    seat.leftOut > 0 && t("seat.leftOut", { count: String(seat.leftOut) }),
  ].filter((note) => typeof note === "string");
}

type Kind = Exclude<SeatStepOf["kind"], "create" | "applyNew">;

// The steps from each state, after reading it, which anybody may.
const STEPS: Record<Seat["state"], Kind[]> = {
  open: ["ask", "terms", "teams", "delete"],
  asked: ["takeBack", "terms", "teams", "delete"],
  applied: ["approve", "refuse", "delete"],
  filled: ["terms", "teams", "remove", "delete"],
};

export const LABEL: Record<Kind, Word> = {
  view: "seat.view",
  mail: "seat.mail",
  terms: "seat.terms",
  ask: "seat.ask",
  teams: "seat.teams",
  apply: "seat.apply",
  withdraw: "seat.withdraw",
  takeBack: "seat.takeBack",
  approve: "seat.approve",
  refuse: "seat.refuse",
  remove: "seat.remove",
  delete: "seat.delete",
};

// The steps offered of a seat. One that names a request or a bot waits
// for it to be told.
export function stepsOf(seat: Seat, mayKeep: boolean | undefined): Kind[] {
  const can = (kind: Kind) =>
    kind === "approve" || kind === "refuse" || kind === "takeBack"
      ? seat.request !== undefined
      : kind === "remove"
        ? seat.bot !== undefined
        : true;
  const own: Kind[] = [];
  // Any member may write to a bot at its seat.
  if (seat.state === "filled") own.push("mail");
  // Neither side's steps flash by before the answer.
  const member = mayKeep === false;
  if (member && seat.state === "open") own.push("apply");
  if (seat.state === "applied" && seat.request?.mine) own.push("withdraw");
  const kept = mayKeep ? STEPS[seat.state].filter(can) : [];
  // A bot's owner takes it out without asking (decision 13).
  if (member && seat.bot?.mine) own.push("remove");
  return ["view", ...own, ...kept];
}
