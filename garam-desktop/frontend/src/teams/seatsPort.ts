import type { SeatsEnv } from "@garam/design/seats/env";
import type { SeatRightKind } from "@garam/design/seats/model";
import type { SeatsPort, SeatState } from "@garam/design/seats/port";
import { useMemo } from "react";

import { useT } from "../i18n";
import { codeOf, message } from "../lib/message";
import type { Core } from "../core/place";
import { answeredInTime } from "../core/tasks";

// The desktop's answers to the seats' screens, each read given its time.
export function seatsPort(core: Core, account = ""): SeatsPort {
  // The version of each seat's terms as they were last read, which a
  // change of them is written over, not the list's.
  const read = new Map<string, number>();
  return {
    seats: async (org) =>
      (await answeredInTime(core.orgSeats(account, org))).map((seat) => ({
        ...seat,
        state: seat.state as string as SeatState,
        teams: seat.teams ?? [],
        teamsApart: seat.teamsApart ?? [],
        bot: seat.bot ?? undefined,
        request: seat.request ?? undefined,
        waiting: seat.waiting ?? undefined,
      })),
    terms: async (org, seat) => {
      const { version, terms } = await answeredInTime(
        core.orgSeatTerms(account, org, seat),
      );
      read.set(seat, version);
      return terms;
    },
    rights: async (org, seat) =>
      (await answeredInTime(core.orgSeatRights(account, org, seat))).map(
        (right) => ({
          ...right,
          kind: right.kind as SeatRightKind,
        }),
      ),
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
    unanswered: (error) => codeOf(error)?.code === "organization.unanswered",
    mayKeep: async (org) => {
      const [answer] = await answeredInTime(
        core.checkPermissions(org, [
          { action: "iam:bot.register", resourceType: "", resource: "" },
        ]),
      );
      return answer?.decision !== "deny";
    },
    // What the seat is for serves as its introduction too.
    create: (org, draft) =>
      core.createSeat(account, org, { ...draft, about: "" }),
    setTeams: (org, seat, teams) =>
      core.setSeatTeams(account, org, seat, teams),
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
      core.changeSeatTerms(
        account,
        org,
        seat,
        read.get(seat) ?? version,
        terms,
      ),
    setShown: (org, seat, shown) =>
      core.showSeatInstructions(account, org, seat, shown),
    ask: (org, seat, member, version, rights) =>
      core.askForSeat(account, org, seat, member, version, rights),
    takeBack: (org, request, version) =>
      core.takeBackSeatRequest(account, org, request, version),
    // Rights that were confirmed are given by the seat's approval alone.
    approve: async (org, request, version, rights) => {
      if (
        rights.length ||
        !(await approveOlder(core, account, org, request, version))
      )
        await core.approveSeatApplication(
          account,
          org,
          request,
          version,
          rights,
        );
    },
    refuse: (org, request, version) =>
      core.refuseSeatApplication(account, org, request, version),
    olderApp: (org, seat) => isOlder(core, org, seat.id, seat.request?.version),
    removeBot: (org, seat, bot) => core.removeSeatBot(account, org, seat, bot),
    mail: (org, seat, body) => core.mailSeat(account, org, seat, body),
    // An empty seat names no bot, which the core takes as none.
    deleteSeat: (org, seat, version, bot) =>
      core.deleteSeat(account, org, seat, version, bot ?? ""),
  };
}

// An app from before the seats waits for its registration to be
// approved, which approving the seat does not do, so such an
// application is approved as that app knows it, while the organization
// still answers that. Its registration is named for its seat
// (garam-server ADR-0393).
const slugOf = (seat: string) => `reg-${seat.slice(seat.lastIndexOf("/") + 1)}`;

async function isOlder(
  core: Core,
  org: string,
  seat: string,
  version: number | undefined,
) {
  try {
    const read = await answeredInTime(core.orgRegistration(org, slugOf(seat)));
    // Terms changed by the seat since are approved by the seat alone.
    return read.state === "requested" && read.soulVersion === version;
  } catch (error) {
    // No registration is a newer app's application.
    const code = codeOf(error)?.code;
    if (code === "organization.registration_none") return false;
    throw error;
  }
}

async function approveOlder(
  core: Core,
  account: string,
  org: string,
  request: string,
  version: number,
) {
  const seats = await answeredInTime(core.orgSeats(account, org));
  const seat = seats.find((s) => s.request?.id === request);
  if (!seat || !(await isOlder(core, org, seat.id, version))) return false;
  await core.approveBot(org, slugOf(seat.id), version);
  return true;
}

// The words of the seats' screens, in the app's catalogue.
export function useSeatsEnv(): SeatsEnv {
  const t = useT();
  return useMemo(() => ({ t, why: (error) => message(error, t) }), [t]);
}
