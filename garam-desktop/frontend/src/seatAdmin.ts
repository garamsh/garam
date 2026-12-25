import {
  RegisteredBotService,
  SeatAdminService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as organization from "../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";
import type * as registeredbot from "../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// What the page asks of the core about an organization's seats
// (ADR-0394). Who may take a step is the platform's answer alone.
export const seatAdminCore = {
  orgSeats: async (org: string) => (await SeatAdminService.Seats(org)) ?? [],
  orgSeatTerms: async (org: string, seat: string) =>
    await SeatAdminService.Terms(org, seat),
  orgSeatRights: async (org: string, seat: string) =>
    (await SeatAdminService.Rights(org, seat)) ?? [],
  createSeat: async (org: string, draft: organization.SeatDraft) =>
    await SeatAdminService.Create(org, draft),
  changeSeatTerms: async (
    org: string,
    seat: string,
    version: number,
    terms: organization.SeatTerms,
  ) => {
    await SeatAdminService.ChangeTerms(org, seat, version, terms);
  },
  showSeatInstructions: async (org: string, seat: string, shown: boolean) => {
    await SeatAdminService.SetShown(org, seat, shown);
  },
  setSeatTeams: async (org: string, seat: string, teams: string[]) => {
    await SeatAdminService.SetTeams(org, seat, teams);
  },
  askForSeat: async (
    org: string,
    seat: string,
    member: string,
    version: number,
    rights: string[],
  ) => {
    await SeatAdminService.Ask(org, seat, member, version, rights);
  },
  takeBackSeatRequest: async (
    org: string,
    request: string,
    version: number,
  ) => {
    await SeatAdminService.TakeBack(org, request, version);
  },
  approveSeatApplication: async (
    org: string,
    request: string,
    version: number,
    rights: string[],
  ) => {
    await SeatAdminService.Approve(org, request, version, rights);
  },
  refuseSeatApplication: async (
    org: string,
    request: string,
    version: number,
  ) => {
    await SeatAdminService.Refuse(org, request, version);
  },
  removeSeatBot: async (org: string, seat: string, bot: string) => {
    await SeatAdminService.RemoveBot(org, seat, bot);
  },
  mailSeat: async (org: string, seat: string, body: string) => {
    await SeatAdminService.Mail(org, seat, body);
  },
  deleteSeat: async (
    org: string,
    seat: string,
    version: number,
    bot: string,
  ) => {
    await SeatAdminService.DeleteSeat(org, seat, version, bot);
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
