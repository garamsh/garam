import {
  AccountService,
  RegistrationService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as account from "../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
import type * as app from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as place from "../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
import type * as registration from "../bindings/github.com/garamsh/garam/garam-desktop/internal/registration";

// The types of what the account takes and answers are generated from
// the core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export { OrgsState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
export { RegistrationState } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
export type SignInCode = account.SignIn;
export type Orgs = app.OrgsAnswer;
export type Registration = place.Registration;
export type Person = account.Person;
export type Notifications = account.Notifications;
export type Connection = registration.Connection;

// Where on garam.sh an organization is made, after the address web gives.
export const NEW_ORGANIZATION = "/console/orgs/new";

// What the page asks of the core about the person's account. The core
// holds the session and the registration token.
export const accountCore = {
  signedIn: async () => await AccountService.SignedIn(),
  startSignIn: async () => await AccountService.StartSignIn(),
  // Waits for the approval; aborting the signal ends the core's wait.
  finishSignIn: async (signal: AbortSignal) => {
    const call = AccountService.FinishSignIn();
    signal.addEventListener("abort", () => void call.cancel());
    await call;
  },
  signOut: async () => {
    await AccountService.SignOut();
  },
  me: async () => await AccountService.Me(),
  // Changes the person's name; answers the one kept, which is trimmed.
  rename: async (name: string) => await AccountService.Rename(name),
  // Which desktop notifications are raised, as the account keeps it.
  notifications: async () => await AccountService.Notifications(),
  // Turns one kind on or off and answers all three as kept.
  setNotification: async (kind: keyof account.Notifications, on: boolean) =>
    await AccountService.SetNotification(kind as account.NotificationKind, on),
  // The language of the app's words, as the account keeps it.
  language: async () => await AccountService.Language(),
  setLanguage: async (language: string) =>
    await AccountService.SetLanguage(language),
  // The address of garam in a browser.
  web: async () => await AccountService.Web(),
  // Asks garam to start again the workspace the place of org's declared
  // bot id stopped on its own; the place starts it once on that word.
  startWorkspace: async (org: string, id: string) => {
    await AccountService.StartWorkspace(org, id);
  },
  orgs: async () => await RegistrationService.Orgs(),
  defaultName: async () => await RegistrationService.DefaultName(),
  connect: async (org: string, name: string) =>
    await RegistrationService.Connect(org, name),
  // True only where the daemon holds this PC's finished registration,
  // which a daemon restart drops.
  connected: async () => await RegistrationService.Connected(),
  progress: async (id: string) => await RegistrationService.Progress(id),
};
