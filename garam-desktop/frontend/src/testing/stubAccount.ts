import type { Core } from "../core/place";

// A signed-in account, for a test to override.
export const stubAccount: Pick<
  Core,
  | "signedIn"
  | "signInEnded"
  | "keyringLocked"
  | "unlockKeyring"
  | "startSignIn"
  | "finishSignIn"
  | "signOut"
  | "signInWays"
  | "sessions"
  | "revokeSession"
  | "me"
  | "rename"
  | "language"
  | "setLanguage"
  | "notifications"
  | "setNotification"
  | "web"
  | "startWorkspace"
> = {
  signedIn: async () => true,
  signInEnded: async () => false,
  keyringLocked: async () => false,
  unlockKeyring: async () => {},
  startSignIn: async () => ({ url: "" }),
  finishSignIn: async () => {},
  signOut: async () => ({ revoked: true }),
  signInWays: async () => ({ ways: [], password: false, providers: [] }),
  sessions: async () => [],
  revokeSession: async () => {},
  me: async () => ({ id: "grn:user:sam", name: "sam", orgs: [] }),
  rename: async (name) => name.trim(),
  language: async () => "system",
  setLanguage: async (language) => language,
  notifications: async () => ({ chats: true, faults: true }),
  setNotification: async (kind, on) => ({
    chats: true,
    faults: true,
    [kind]: on,
  }),
  web: async () => "https://garam.example",
  startWorkspace: async () => {},
};
