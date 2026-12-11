import type { Core } from "./place";

// A place whose bots are signed in to Claude, for a test to override.
export const stubLogin: Pick<
  Core,
  "login" | "startLogin" | "answerLogin" | "cancelLogin"
> = {
  login: async () => ({
    state: "read",
    login: { state: "loggedIn", account: "sam@example.com" },
  }),
  startLogin: () => new Promise(() => {}),
  answerLogin: () => new Promise(() => {}),
  cancelLogin: () => new Promise(() => {}),
};
