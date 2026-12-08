import { Call } from "@wailsio/runtime";

// What the person is shown to approve a sign-in. ExpiresIn is the
// seconds the code lives.
export interface SignInCode {
  url: string;
  userCode: string;
  expiresIn: number;
}

export interface Org {
  id: string;
  name: string;
}

// The organizations this PC may be connected to, or why there is none.
export type Orgs =
  { state: "allowed"; orgs: Org[] } | { state: "noOrg" | "notAllowed" };

// How far the handover of the token has come, as the daemon holds it.
export interface Registration {
  id: string;
  state:
    "Pending" | "Claimed" | "Registered" | "Failed" | "Expired" | "unknown";
  // What the connector reported.
  message: string;
}

// Who is signed in, and the organizations they belong to.
export interface Person {
  name: string;
  orgs: Org[] | null;
}

export interface Connection {
  place: { name: string };
  registration: Registration;
}

const ACCOUNT =
  "github.com/garamsh/garam/garam-desktop/internal/app.AccountService";
const REGISTRATION =
  "github.com/garamsh/garam/garam-desktop/internal/app.RegistrationService";

// What the page asks of the core about the person's account. The core
// holds the session and the registration token.
export const accountCore = {
  signedIn: async () => (await Call.ByName(`${ACCOUNT}.SignedIn`)) as boolean,
  startSignIn: async () =>
    (await Call.ByName(`${ACCOUNT}.StartSignIn`)) as SignInCode,
  // Waits for the approval; aborting the signal ends the core's wait.
  finishSignIn: async (signal: AbortSignal) => {
    const call = Call.ByName(`${ACCOUNT}.FinishSignIn`);
    signal.addEventListener("abort", () => void call.cancel());
    await call;
  },
  signOut: async () => {
    await Call.ByName(`${ACCOUNT}.SignOut`);
  },
  me: async () => (await Call.ByName(`${ACCOUNT}.Me`)) as Person,
  // The address of garam in a browser.
  web: async () => (await Call.ByName(`${ACCOUNT}.Web`)) as string,
  orgs: async () => (await Call.ByName(`${REGISTRATION}.Orgs`)) as Orgs,
  defaultName: async () =>
    (await Call.ByName(`${REGISTRATION}.DefaultName`)) as string,
  connect: async (org: string, name: string) =>
    (await Call.ByName(`${REGISTRATION}.Connect`, org, name)) as Connection,
  // True only where the daemon holds this PC's finished registration,
  // which a daemon restart drops.
  connected: async () =>
    (await Call.ByName(`${REGISTRATION}.Connected`)) as boolean,
  progress: async (id: string) =>
    (await Call.ByName(`${REGISTRATION}.Progress`, id)) as Registration,
};
