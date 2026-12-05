import type { Core } from "./place";

// A signed-in account that connects nothing, for a test to override.
export const stubAccount: Pick<
  Core,
  | "signedIn"
  | "startSignIn"
  | "finishSignIn"
  | "signOut"
  | "orgs"
  | "defaultName"
  | "connect"
  | "progress"
> = {
  signedIn: async () => true,
  startSignIn: async () => ({ url: "", userCode: "", expiresIn: 600 }),
  finishSignIn: async () => {},
  signOut: async () => {},
  orgs: async () => ({ state: "allowed", orgs: [] }),
  defaultName: async () => "",
  connect: () => new Promise(() => {}),
  progress: () => new Promise(() => {}),
};
