import {
  PersonalBotService,
  RegisteredBotService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as registeredbot from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// The types of what the registered bots take and answer are generated
// from the core's Go types (make -C garam-desktop gen); these are the
// page's names for them.
export type Registration = registeredbot.Registration;
export type SeatView = registeredbot.SeatView;
export type SeatChoice = registeredbot.Choice;
export type Withheld = registeredbot.Given;
export type OtherPCBot = app.OtherPCBot;
export {
  GivenKind as WithheldKind,
  State as RegistrationState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// What the page asks of the core about the bots this PC runs for the
// organizations (ADR-0258, ADR-0394).
export const registeredBotCore = {
  // This PC's registrations in every state, with the state the
  // organization last answered.
  registrations: async () => (await RegisteredBotService.List()) ?? [],
  // The seats of the organizations that wait on the owner or hold their
  // bot (ADR-0394).
  seats: async () => (await RegisteredBotService.Seats()) ?? [],
  // Answers an organization's request, naming the version read. Accepting
  // makes the seat's bot on this PC.
  acceptSeat: async (
    org: string,
    request: string,
    version: number,
    choice: SeatChoice,
  ) => await RegisteredBotService.AcceptSeat(org, request, version, choice),
  declineSeat: async (org: string, request: string, version: number) =>
    await RegisteredBotService.DeclineSeat(org, request, version),
  // Answers later instructions of the seat the owner's bot is in.
  acceptSeatTerms: async (org: string, seat: string, version: number) =>
    await RegisteredBotService.AcceptSeatTerms(org, seat, version),
  declineSeatTerms: async (org: string, seat: string, version: number) =>
    await RegisteredBotService.DeclineSeatTerms(org, seat, version),
  // Has the seat's bot run on this PC instead of where it runs.
  bringSeatBot: async (org: string, seat: string, choice: SeatChoice) =>
    await RegisteredBotService.BringSeatBot(org, seat, choice),
  // Reads where each registration stands, which makes the bot of one
  // that was accepted and disconnects the bot of one that ended.
  refreshRegistrations: async () => {
    await RegisteredBotService.Refresh();
  },
  // Closes the notice of what of the owner's was taken from the bot
  // (ADR-0394 decision 7), for what they were shown.
  seenWithheld: async (id: string, shown: Withheld[]) => {
    await RegisteredBotService.SeenWithheld(id, shown);
  },
  // Ends a registration with the organization. The registered bot stays
  // on this PC, disconnected; a bot of the owner's that was its SOUL is
  // not touched.
  endRegistered: async (id: string) => {
    await RegisteredBotService.End(id);
  },
  // Whether garam answers for the personal bot, or holds none for it
  // yet.
  botSwitch: async (bot: string) => await PersonalBotService.Switch(bot),
  // Switches the personal bot on or off and answers it as garam now
  // holds it.
  setBotOn: async (bot: string, on: boolean) =>
    await PersonalBotService.SetOn(bot, on),
  // The bots garam holds for the owner's other PCs.
  otherPCBots: async () => (await PersonalBotService.OtherPCs()) ?? [],
  // Deletes garam's record of one. False where garam did not answer.
  deleteOtherPCBot: async (grn: string) =>
    await PersonalBotService.DeleteOtherPC(grn),
  // What garam's record of the personal bots is missing: bots it holds
  // none for, and deleted bots whose record it still holds.
  personalBotTrouble: async () => {
    const trouble = await PersonalBotService.Trouble();
    return {
      undeclared: trouble.undeclared ?? [],
      undeleted: trouble.undeleted ?? [],
    };
  },
};
