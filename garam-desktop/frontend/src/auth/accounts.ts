import { createContext, useContext } from "react";

import type { Word } from "../messages.en";
import type {
  AccountsAnswer,
  CloudAccount,
  Engine,
  EngineAccount,
  LoginSession,
} from "../core/place";

// The engines the app shows accounts of, in the screen's order, by the
// names their makers give them. opencode has none: its bots run on a
// model key alone (bot ADR 0138).
export const ENGINES = [
  { harness: "claude-code", name: "Claude" },
  { harness: "codex", name: "Codex" },
];

// The engines the app signs in under Settings' AI accounts; the others
// take the engine's own command.
export const SIGNS_IN = ["claude-code", "codex"];

export const engineName = (harness: string) =>
  ENGINES.find((engine) => engine.harness === harness)?.name ?? harness;

// The account a sign-in adds (ACCT-5).
export const NEW_ACCOUNT = "new";

// The account an engine has from the start (ACCT-1).
export const DEFAULT_ACCOUNT = "default";

// The method of a sign-in to a Claude Console account (LOGIN-13).
export const CONSOLE = "console";
// The method of Codex's sign-in by a code, asked for where the one that
// comes back from the browser does not (LOGIN-14).
export const CODE = "code";

// The engine's usual sign-in, asked for whatever the account had before.
export const USUAL = "";

// How the account was signed in to, none where it was not or by the
// engine's usual sign-in (ACCT-1).
export const methodOf = (answer: AccountsAnswer | undefined, id: string) =>
  answer?.accounts?.find((account) => account.id === id)?.method || undefined;

// The engine the app adds further accounts of (ACCT-5).
export const ADDS = "claude-code";

// How often the accounts are read again: a sign-in is needed, or ends,
// without the person having done anything here.
export const ACCOUNTS_EVERY = 10_000;

// One usage limit of an account, as the engine last reported it.
export interface UsageLimit {
  window: "fiveHour" | "week" | "month";
  // The share used, 0 to 100, absent where the engine named none.
  percent?: number;
  // The engine refused a request on this limit.
  limited?: boolean;
  resetsAt?: string;
  // When the engine said this.
  asOf: string;
}

// An account as the screen draws it. A daemon that answers neither
// member shows neither part.
export type ShownAccount = Omit<EngineAccount, "usage"> & {
  usage?: UsageLimit[];
};

// What the daemon calls the engine's own login until the engine named
// its owner.
const UNNAMED = "This PC's login";

export const accountName = (
  account: Pick<EngineAccount, "id" | "label">,
  t: (word: Word) => string,
) =>
  account.id === "default" ? accountLabel(account.label, t) : account.label;

// An account the daemon names by its label alone.
export const accountLabel = (label: string, t: (word: Word) => string) =>
  label === UNNAMED ? t("aiAccounts.ofPc") : label;

// An account as the screen draws it. A window a later daemon adds has
// no name here, so its limit is not drawn.
export const shownAccount = (account: EngineAccount): ShownAccount => ({
  ...account,
  usage: account.usage?.flatMap(({ window, percent, resetsAt, ...rest }) =>
    window === "fiveHour" || window === "week" || window === "month"
      ? [
          {
            ...rest,
            window,
            percent: percent ?? undefined,
            resetsAt: resetsAt ?? undefined,
          },
        ]
      : [],
  ),
});

export interface Switches {
  // Null where nothing has set it yet.
  claude: boolean | null;
  codex: boolean;
}

// What the screen asks of a place that moves bots between accounts. A
// Core without it shows no switch of either kind.
export interface AccountSwitching {
  // Has the engine's bots go on with the account once the answer each
  // is giving ends.
  use?(harness: string, account: string): Promise<AccountsAnswer>;
  // Whether a reached limit moves on to the next account, by engine,
  // and nothing where the place has no such switches.
  auto(): Promise<Switches | undefined>;
  setAuto(harness: string, on: boolean): Promise<void>;
  // Sets Claude's switch where nothing has set it.
  settle(on: boolean): Promise<void>;
  // Has a bot kept to accounts of its own run on the one in use.
  follow?(bot: string): Promise<void>;
}

// The clouds Claude Code's settings on this PC name (bot ADR 0137). Each
// call answers them as they are then.
export interface Clouds {
  list(): Promise<CloudAccount[]>;
  // Has every bot on Claude Code run on the cloud.
  use(): Promise<CloudAccount[]>;
  // Has them run on the logins again.
  leave(): Promise<CloudAccount[]>;
  // Runs the command the settings name to sign in to the cloud with.
  signIn(): Promise<CloudAccount[]>;
}

// An account nothing runs on until the person signs in to it. One the
// daemon is not sure of (signIn "mayBeNeeded") is not asked for.
export const needsSignIn = (account: EngineAccount) =>
  account.signIn
    ? account.signIn === "needed"
    : account.state === "expired" || account.state === "missing";

// Why a sign-in failed, in the app's own words: the daemon's message is
// for its log and names what the person cannot act on (LOGIN-3).
export const failedSignIn = (session: LoginSession): Word =>
  session.reason === "codeRefused"
    ? "claude.codeRefused"
    : session.reason === "timedOut"
      ? "claude.timedOut"
      : session.reason === "unsupported"
        ? "aiAccounts.signInUnsupported"
        : "claude.failed";

export interface EngineAccounts {
  // Absent until the first answer.
  answer?: AccountsAnswer;
  // Why the latest read failed.
  failure?: unknown;
  // The latest change did not take. A read does not clear it.
  changeFailed?: boolean;
}

// A sign-in under way for one of an engine's accounts.
export interface SigningIn {
  account: string;
  // CONSOLE, CODE, or none for the engine's usual sign-in.
  method?: string;
  // The daemon is too old for the method asked for last.
  older?: boolean;
  session?: LoginSession;
  // A code went to the session, so its failure is the code's.
  sent: boolean;
  // The latest code was not taken.
  wrong: boolean;
  // The sign-in did not happen, for a reason that is not a code.
  failed: boolean;
  // It failed for want of the engine on this PC.
  notInstalled?: boolean;
  // The code did not reach the session.
  unsent?: boolean;
  // A wrong code's session is being replaced, so its address is stale.
  renewing?: boolean;
}

export interface Accounts {
  engines: Record<string, EngineAccounts>;
  // The account each waiting bot waits for a sign-in of (ACCT-6).
  waiting: ReadonlyMap<string, { harness: string; account: string }>;
  signing: Record<string, SigningIn>;
  // Without a method the account is signed in as it was before, and with
  // USUAL by the engine's usual sign-in.
  signIn: (harness: string, account: string, method?: string) => void;
  // Answers whether the code reached the session.
  answerCode: (harness: string, code: string) => Promise<boolean>;
  // Gives the sign-in up.
  cancel: (harness: string) => void;
  openAgain: (harness: string) => void;
  // Runs a change that answers the accounts and keeps the answer.
  change: (
    harness: string,
    call: () => Promise<AccountsAnswer>,
  ) => Promise<void>;
  refresh: () => void;
}

export const AccountsContext = createContext<Accounts>({
  engines: {},
  waiting: new Map(),
  signing: {},
  signIn: () => {},
  answerCode: async () => true,
  cancel: () => {},
  openAgain: () => {},
  change: async () => {},
  refresh: () => {},
});

export const useAccounts = () => useContext(AccountsContext);

// An engine the catalog names no host for is one no bot is made on yet:
// a bot given no sites could reach no model on it (garam#2635). null is
// an engine the catalog lacks, of which nothing is known.
export function unready(engine: Engine): boolean {
  return engine.hosts?.length === 0;
}
