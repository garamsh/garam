import type { SeatAdminCore } from "../core/seatAdmin";

// An organization with no seat, for a test to override.
export const stubSeatAdmin: SeatAdminCore = {
  orgSeats: async () => [],
  orgSeatTerms: async () => ({ version: 1, terms: { name: "", job: "" } }),
  orgSeatRights: async () => [],
  createSeat: async () => ({ teamsFailed: false }),
  changeSeatTerms: async () => {},
  showSeatInstructions: async () => {},
  setSeatTeams: async () => {},
  askForSeat: async () => {},
  takeBackSeatRequest: async () => {},
  approveSeatApplication: async () => {},
  refuseSeatApplication: async () => {},
  removeSeatBot: async () => {},
  mailSeat: async () => {},
  deleteSeat: async () => {},
  applyForSeat: async () => {},
  withdrawSeatApplication: async () => {},
};
