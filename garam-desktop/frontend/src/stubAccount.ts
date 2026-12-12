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
  | "notifications"
  | "setNotifications"
  | "web"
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
  notifications: async () => ({ chats: true, handOffs: true, faults: true }),
  setNotifications: async (kinds) => kinds,
  web: async () => "https://garam.example",
  orgs: async () => ({ state: OrgsState.OrgsAllowed, orgs: [] }),
  defaultName: async () => "",
  connect: () => new Promise(() => {}),
  connected: async () => false,
  progress: () => new Promise(() => {}),
};
