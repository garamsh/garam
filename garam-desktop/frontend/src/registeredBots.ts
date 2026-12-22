import {
  PersonalBotService,
  RegisteredBotService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as registeredbot from "../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// The types of what the registered bots take and answer are generated
// from the core's Go types (make -C garam-desktop gen); these are the
// page's names for them.
export type Registration = registeredbot.Registration;
export { State as RegistrationState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";

// What the page asks of the core about the bots this PC runs for the
// organizations (ADR-0251, ADR-0258). Only a name and a SOUL cross to an
// organization; the core tells it where the bot would run.
export const registeredBotCore = {
  // This PC's registrations in every state, with the state the
  // organization last answered.
  registrations: async () => (await RegisteredBotService.List()) ?? [],
  // Offers a bot to the organization by its name and SOUL; an
  // administrator accepts or refuses it.
  offerBot: async (
    org: string,
    name: string,
    soul: string,
    workspaceKind = "",
  ) => await RegisteredBotService.Request(org, { name, soul, workspaceKind }),
  // Reads where each registration stands, which makes the bot of one
  // that was accepted and disconnects the bot of one that ended.
  refreshRegistrations: async () => {
    await RegisteredBotService.Refresh();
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
