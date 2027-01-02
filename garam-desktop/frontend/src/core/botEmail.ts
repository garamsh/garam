import { BotEmailService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as account from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";

// The types of what a bot's email answers are generated from the core's
// Go types (make -C garam-desktop gen); these are the page's names for
// them.
export type EmailParty = account.EmailParty;
export type BotEmailChange = account.BotEmailChange;
export type BotEmail = Omit<
  account.BotEmail,
  "addresses" | "readers" | "domains"
> & {
  addresses: string[];
  readers: EmailParty[];
  domains: account.EmailDomain[];
};

// An email with the lists a Go slice may leave null.
const whole = (email: account.BotEmail): BotEmail => ({
  ...email,
  addresses: email.addresses ?? [],
  readers: email.readers ?? [],
  domains: email.domains ?? [],
});

// What the page asks of the core about the email of a bot that an
// organization holds (ADR-0482). `bot` is its slug there.
export const botEmailCore = {
  botEmail: async (org: string, bot: string) =>
    whole(await BotEmailService.Read(org, bot)),
  setBotEmail: async (org: string, bot: string, change: BotEmailChange) =>
    whole(await BotEmailService.Set(org, bot, change)),
  // The active members and the teams that may be added to read it.
  emailReaders: async (org: string) =>
    (await BotEmailService.Readers(org)) ?? [],
  // False where the server does not know the request.
  askForEmailDomain: async (org: string) =>
    await BotEmailService.AskForDomain(org),
};
