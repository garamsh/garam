import type { SeatsEnv } from "@garam/design/seats/env";
import type { SeatRightKind } from "@garam/design/seats/model";
import type { SeatsPort, SeatState } from "@garam/design/seats/port";
import { useMemo } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import { answeredInTime } from "./tasks";

// The desktop's answers to the seats' screens, each read given its time.
export function seatsPort(core: Core): SeatsPort {
  return {
    seats: async (org) =>
      (await answeredInTime(core.orgSeats(org))).map((seat) => ({
        ...seat,
        state: seat.state as string as SeatState,
        teams: seat.teams ?? [],
        teamsApart: seat.teamsApart ?? [],
        bot: seat.bot ?? undefined,
        request: seat.request ?? undefined,
        waiting: seat.waiting ?? undefined,
      })),
    terms: (org, seat) => answeredInTime(core.orgSeatTerms(org, seat)),
    rights: async (org, seat) =>
      (await answeredInTime(core.orgSeatRights(org, seat))).map((right) => ({
        ...right,
        kind: right.kind as SeatRightKind,
      })),
    members: async (org) =>
      ((await answeredInTime(core.members(org))) ?? []).map((member) => ({
        id: member.id,
        name: member.name || (member.id.split("/").pop() ?? member.id),
      })),
    teams: async (org) =>
      (await answeredInTime(core.teams(org))).map((team) => ({
        id: team.grn,
        name: team.name,
      })),
    mayKeep: async (org) => {
      const [answer] = await answeredInTime(
        core.checkPermissions(org, [
          { action: "iam:bot.register", resourceType: "", resource: "" },
        ]),
      );
      return answer?.decision !== "deny";
    },
    // What the seat is for serves as its introduction too.
    create: (org, draft) => core.createSeat(org, { ...draft, about: "" }),
    setTeams: (org, seat, teams) => core.setSeatTeams(org, seat, teams),
    apply: (org, of) =>
      core.applyForSeat(
        org,
        "seat" in of
          ? { ...of, name: "", job: "", instructions: "" }
          : { seat: "", version: 0, ...of.terms },
      ),
    withdraw: (org, request, version) =>
      core.withdrawSeatApplication(org, request, version),
    changeTerms: (org, seat, version, terms) =>
      core.changeSeatTerms(org, seat, version, terms),
    setShown: (org, seat, shown) => core.showSeatInstructions(org, seat, shown),
    ask: (org, seat, member, version, rights) =>
      core.askForSeat(org, seat, member, version, rights),
    takeBack: (org, request, version) =>
      core.takeBackSeatRequest(org, request, version),
    approve: (org, request, version, rights) =>
      core.approveSeatApplication(org, request, version, rights),
    refuse: (org, request, version) =>
      core.refuseSeatApplication(org, request, version),
    removeBot: (org, seat, bot) => core.removeSeatBot(org, seat, bot),
    mail: (org, seat, body) => core.mailSeat(org, seat, body),
    // An empty seat names no bot, which the core takes as none.
    deleteSeat: (org, seat, version, bot) =>
      core.deleteSeat(org, seat, version, bot ?? ""),
  };
}

// The words of the seats' screens, in the app's catalogue.
export function useSeatsEnv(): SeatsEnv {
  const t = useT();
  return useMemo(() => ({ t, why: (error) => message(error, t) }), [t]);
}
