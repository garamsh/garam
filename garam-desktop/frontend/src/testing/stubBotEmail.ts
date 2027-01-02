import type { BotEmail } from "../core/botEmail";
import type { Core } from "../core/place";

// The email of a bot its owner may set, off and on no address, for a
// test to build on.
export const emailOf = (over: Partial<BotEmail> = {}): BotEmail => ({
  known: true,
  on: false,
  available: true,
  value: "allow",
  addresses: [],
  responsible: { grn: "grn:root/iam/user/seoyeon", name: "박서연", you: true },
  readers: [],
  mayConfigure: true,
  version: 0,
  domains: [{ id: "d1", name: "agents.seum.kr" }],
  sendingStopped: false,
  ...over,
});

// A server with no email, for a test to override.
export const stubBotEmail: Pick<
  Core,
  | "botEmail"
  | "setBotEmail"
  | "emailReaders"
  | "askForEmailDomain"
  | "emailThread"
  | "answerEmailSend"
  | "saveEmailAttachment"
> = {
  botEmail: async () => emailOf({ known: false }),
  setBotEmail: async () => emailOf(),
  emailReaders: async () => [],
  askForEmailDomain: async () => true,
  emailThread: async () => ({
    known: false,
    gone: false,
    subject: "",
    emails: [],
    sends: [],
    sendsUnread: false,
    responsible: null,
  }),
  answerEmailSend: async () => {},
  saveEmailAttachment: async () => {},
};
