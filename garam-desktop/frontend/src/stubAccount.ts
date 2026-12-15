import { OrgsState } from "./account";
import type { Core } from "./place";

// A signed-in account that connects nothing, for a test to override.
export const stubAccount: Pick<
  Core,
  | "signedIn"
  | "startSignIn"
  | "finishSignIn"
  | "signOut"
  | "me"
  | "rename"
  | "language"
  | "setLanguage"
  | "notifications"
  | "setNotification"
  | "web"
  | "startWorkspace"
  | "orgs"
  | "defaultName"
  | "connect"
  | "connected"
  | "progress"
> = {
  signedIn: async () => true,
  startSignIn: async () => ({ url: "", userCode: "", expiresIn: 600 }),
  finishSignIn: async () => {},
  signOut: async () => {},
  me: async () => ({ name: "sam", orgs: [] }),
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
  orgs: async () => ({ state: OrgsState.OrgsAllowed, orgs: [] }),
  defaultName: async () => "",
  connect: () => new Promise(() => {}),
  connected: async () => false,
  progress: () => new Promise(() => {}),
};
