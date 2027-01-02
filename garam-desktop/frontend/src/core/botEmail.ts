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

export type Mailbox = account.Mailbox;
export type EmailFile = account.EmailFile;
export type EmailAttachment = account.EmailAttachment;
export type EmailAnswer = account.EmailAnswer;
export type Email = Omit<account.Email, "to" | "cc" | "attachments"> & {
  to: Mailbox[];
  cc: Mailbox[];
  attachments: EmailAttachment[];
};
export type EmailSend = Omit<
  account.EmailSend,
  "to" | "attachments" | "why" | "askedBy"
> & {
  to: account.EmailSentTo[];
  attachments: EmailAttachment[];
  why: string[];
  askedBy: string[];
};
export interface EmailThread {
  known: boolean;
  gone: boolean;
  subject: string;
  emails: Email[];
  sends: EmailSend[];
  sendsUnread: boolean;
  // Who alone answers, deletes and takes out of the spam folder.
  responsible: EmailParty | null;
  responsibleUnread: boolean;
}

export type EmailThreadLine = Omit<account.EmailThreadLine, "with"> & {
  with: Mailbox[];
};
export type UnownedEmail = Omit<account.UnownedEmail, "addresses"> & {
  addresses: string[];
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
  // A thread of its email, the oldest first.
  emailThread: async (
    org: string,
    bot: string,
    thread: string,
  ): Promise<EmailThread> => {
    const read = await BotEmailService.Thread(org, bot, thread);
    return {
      ...read,
      emails: (read.emails ?? []).map((one) => ({
        ...one,
        to: one.to ?? [],
        cc: one.cc ?? [],
        attachments: one.attachments ?? [],
      })),
      sends: (read.sends ?? []).map((one) => ({
        ...one,
        to: one.to ?? [],
        attachments: one.attachments ?? [],
        why: one.why ?? [],
        askedBy: one.askedBy ?? [],
      })),
    };
  },
  // Presses on what the bot asked to send.
  answerEmailSend: async (
    org: string,
    bot: string,
    send: string,
    answer: EmailAnswer,
  ) => await BotEmailService.Answer(org, bot, send, answer),
  // What is taken for spam, the newest first.
  emailSpam: async (org: string, bot: string): Promise<EmailThreadLine[]> =>
    ((await BotEmailService.Spam(org, bot)) ?? []).map((one) => ({
      ...one,
      with: one.with ?? [],
    })),
  emailIsNoSpam: async (org: string, bot: string, email: string) =>
    await BotEmailService.NotSpam(org, bot, email),
  deleteEmailThread: async (org: string, bot: string, thread: string) =>
    await BotEmailService.DeleteThread(org, bot, thread),
  // Lets the organization's bots write to an address again that an email
  // came back from.
  writeToReturned: async (org: string, address: string) =>
    await BotEmailService.WriteAgain(org, address),
  // The bots whose email nobody answers for.
  unownedEmail: async (org: string): Promise<UnownedEmail[]> =>
    ((await BotEmailService.Unowned(org)) ?? []).map((one) => ({
      ...one,
      addresses: one.addresses ?? [],
    })),
  // Names who answers for it, by their GRN.
  answerForEmail: async (org: string, bot: string, person: string) =>
    await BotEmailService.AnswerFor(org, bot, person),
  deleteUnownedEmail: async (org: string, bot: string) =>
    await BotEmailService.DeleteUnowned(org, bot),
  // Saves an attachment where the person chooses, or nowhere.
  saveEmailAttachment: async (org: string, bot: string, file: EmailFile) =>
    await BotEmailService.SaveAttachment(org, bot, file),
};
