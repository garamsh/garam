import type { Word } from "../messages.en";

// Why a bot of this PC can do no task now, or why its last run ended, by
// the word this PC's core has for it. A word this app does not know is
// told as no more.
export const UNABLE: Record<string, Word | undefined> = {
  planNotPersonal: "assign.unable.plan",
  engineManaged: "assign.unable.managed",
  engineNotConfined: "assign.unable.engine",
  signInNeeded: "assign.unable.signIn",
  signInLost: "assign.unable.signIn",
  engineUnanswered: "assign.unable.unanswered",
  developerMode: "assign.unable.developer",
  daemonOlder: "assign.unable.older",
  paused: "assign.unable.paused",
  workspace: "assign.unable.workspace",
  keyGiven: "assign.unable.keyGiven",
  keyLimit: "assign.unable.keyLimit",
  usageLimit: "assign.unable.usageLimit",
  checking: "assign.unable.checking",
  noModelKey: "assign.unable.noKey",
  modelKeyMissing: "assign.unable.noKey",
  modelKeyRefused: "assign.unable.noKey",
  modelKeysUnlisted: "assign.unable.keysUnread",
};
