import {
  BotRequestService,
  RegisteredBotService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { BotRequest as BotRequestOf } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
import type * as registeredbot from "../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// The types of what the registered bots take and answer are generated
// from the core's Go types (make -C garam-desktop gen); these are the
// page's names for them.
export type BotRequest = BotRequestOf;
export type Registration = registeredbot.Registration;
export { State as RegistrationState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// What the page asks of the core about the bots this PC runs for the
// organizations (ADR-0251, ADR-0258). Only a name and a SOUL cross to an
// organization; the core tells it where the bot would run.
export const registeredBotCore = {
  // This PC's registrations in every state, with the state the
  // organization last answered.
  registrations: async () => (await RegisteredBotService.List()) ?? [],
  // The organizations' invitations to the owner, which wait for an
  // answer.
  invitations: async () => (await RegisteredBotService.Invitations()) ?? [],
  // Offers a bot to the organization by its name and SOUL; an
  // administrator accepts or refuses it.
  offerBot: async (
    org: string,
    name: string,
    soul: string,
    workspaceKind = "",
  ) => await RegisteredBotService.Request(org, { name, soul, workspaceKind }),
  // Answers an invitation with the name and SOUL of a bot.
  answerInvitation: async (
    id: string,
    name: string,
    soul: string,
    workspaceKind = "",
  ) => await RegisteredBotService.Answer(id, { name, soul, workspaceKind }),
  // Reads where each registration stands, which makes the bot of one
  // that was accepted and removes the bot of one that ended.
  refreshRegistrations: async () => {
    await RegisteredBotService.Refresh();
  },
  // The bots organizations asked the person to create, which wait for
  // an answer (#2794).
  botRequests: async () => (await BotRequestService.List()) ?? [],
  // Accepts a request: the bot belongs to the organization.
  acceptBotRequest: async (id: string) => await BotRequestService.Accept(id),
  refuseBotRequest: async (id: string) => await BotRequestService.Refuse(id),
  // Ends a registration with the organization. The registered bot is
  // removed from this PC; a bot of the owner's that was its SOUL is
  // not touched.
  endRegistered: async (id: string) => {
    await RegisteredBotService.End(id);
  },
};
