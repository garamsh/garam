import { type Core, LoginState } from "./place";

// A place whose bots are signed in to Claude, for a test to override.
export const stubLogin: Pick<
  Core,
  "login" | "startLogin" | "answerLogin" | "cancelLogin"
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
};
