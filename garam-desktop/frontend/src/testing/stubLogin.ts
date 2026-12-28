import { AccountsState, type Core, LoginState } from "../core/place";

// A place whose bots are signed in to Claude, for a test to override.
export const stubLogin: Pick<
  Core,
  | "login"
  | "startLogin"
  | "answerLogin"
  | "cancelLogin"
  | "startBotLogin"
  | "startOwnLogin"
  | "cancelBotLogin"
  | "accountLogin"
  | "startAccountLogin"
  | "answerAccountLogin"
  | "cancelAccountLogin"
  | "listAccounts"
  | "leftRecords"
  | "openLeftRecords"
  | "orderAccounts"
  | "renameAccount"
  | "removeAccount"
> = {
  login: async () => ({
    state: LoginState.LoginRead,
    login: {
      harness: "claude-code",
      state: "loggedIn",
      account: "sam@example.com",
    },
    detail: "",
  }),
  startLogin: () => new Promise(() => {}),
  answerLogin: () => new Promise(() => {}),
  cancelLogin: () => new Promise(() => {}),
  startBotLogin: () => new Promise(() => {}),
  startOwnLogin: () => new Promise(() => {}),
  cancelBotLogin: () => new Promise(() => {}),
  accountLogin: () => new Promise(() => {}),
  startAccountLogin: () => new Promise(() => {}),
  answerAccountLogin: () => new Promise(() => {}),
  cancelAccountLogin: () => new Promise(() => {}),
  // A place that keeps no accounts of an engine besides its own login.
  listAccounts: async () => ({
    state: AccountsState.AccountsNone,
    accounts: [],
    detail: "",
  }),
  leftRecords: async () => [],
  openLeftRecords: () => new Promise(() => {}),
  orderAccounts: () => new Promise(() => {}),
  renameAccount: () => new Promise(() => {}),
  removeAccount: () => new Promise(() => {}),
};
