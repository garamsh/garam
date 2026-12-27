import {
  RegisteredBotService,
  SeatAdminService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as organization from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";
import type * as registeredbot from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// What the page asks of the core about an organization's seats
// (ADR-0394). Who may take a step is the platform's answer alone.
// account is the person the screen shows: a step for another than the one
// signed in is refused.
export const seatAdminCore = {
  orgSeats: async (account: string, org: string) =>
    (await SeatAdminService.Seats(account, org)) ?? [],
  orgSeatTerms: async (account: string, org: string, seat: string) =>
    await SeatAdminService.Terms(account, org, seat),
  orgSeatRights: async (account: string, org: string, seat: string) =>
    (await SeatAdminService.Rights(account, org, seat)) ?? [],
  createSeat: async (
    account: string,
    org: string,
    draft: organization.SeatDraft,
  ) => await SeatAdminService.Create(account, org, draft),
  changeSeatTerms: async (
    account: string,
    org: string,
    seat: string,
    version: number,
    terms: organization.SeatTerms,
  ) => {
    await SeatAdminService.ChangeTerms(account, org, seat, version, terms);
  },
  showSeatInstructions: async (
    account: string,
    org: string,
    seat: string,
    shown: boolean,
  ) => {
    await SeatAdminService.SetShown(account, org, seat, shown);
  },
  setSeatTeams: async (
    account: string,
    org: string,
    seat: string,
    teams: string[],
  ) => {
    await SeatAdminService.SetTeams(account, org, seat, teams);
  },
  askForSeat: async (
    account: string,
    org: string,
    seat: string,
    member: string,
    version: number,
    rights: string[],
  ) => {
    await SeatAdminService.Ask(account, org, seat, member, version, rights);
  },
  takeBackSeatRequest: async (
    account: string,
    org: string,
    request: string,
    version: number,
  ) => {
    await SeatAdminService.TakeBack(account, org, request, version);
  },
  approveSeatApplication: async (
    account: string,
    org: string,
    request: string,
    version: number,
    rights: string[],
  ) => {
    await SeatAdminService.Approve(account, org, request, version, rights);
  },
  refuseSeatApplication: async (
    account: string,
    org: string,
    request: string,
    version: number,
  ) => {
    await SeatAdminService.Refuse(account, org, request, version);
  },
  removeSeatBot: async (
    account: string,
    org: string,
    seat: string,
    bot: string,
  ) => {
    await SeatAdminService.RemoveBot(account, org, seat, bot);
  },
  mailSeat: async (
    account: string,
    org: string,
    seat: string,
    body: string,
  ) => {
    await SeatAdminService.Mail(account, org, seat, body);
  },
  deleteSeat: async (
    account: string,
    org: string,
    seat: string,
    version: number,
    bot: string,
  ) => {
    await SeatAdminService.DeleteSeat(account, org, seat, version, bot);
  },
  // A member's own application, for an empty seat or for one they write
  // the terms of.
  applyForSeat: async (org: string, of: registeredbot.Application) => {
    await RegisteredBotService.ApplyForSeat(org, of);
  },
  withdrawSeatApplication: async (
    org: string,
    request: string,
    version: number,
  ) => {
    await RegisteredBotService.WithdrawSeatApplication(org, request, version);
  },
};

export type SeatAdminCore = typeof seatAdminCore;
