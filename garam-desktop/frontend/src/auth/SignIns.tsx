import { useBusyHands } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";

import { settledSwitches } from "./autoSwitch";
import { useT } from "../i18n";
import { HELP, HelpLink } from "../lib/help";
import { useBotsHere } from "../lib/platform";
import type { AccountsAnswer, Core, LoginAnswer } from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import {
  type Accounts,
  ACCOUNTS_EVERY,
  ADDS,
  AccountsContext,
  CODE,
  CONSOLE,
  type EngineAccounts,
  engineName,
  methodOf,
  ENGINES,
  needsSignIn,
  type SigningIn,
  useAccounts,
  USUAL,
} from "./accounts";
import { CopyAddress } from "./CopyAddress";

// How often a sign-in the daemon is still working on is read again.
const FOLLOW_EVERY = 2_000;

const RUNNING = ["starting", "waitingForCode", "verifying"];

// The sign-in button of a card, a row or a chat, as large as the switch.
export const SIGN_IN = "h-8.5 rounded-row px-4 text-sm font-semibold";

// Whether the daemon may have ended the session by itself, so it is read
// again: a session that takes no code finishes once the person is done
// in the browser (LOGIN-10), and one that waits for a code ends when
// that wait does (LOGIN-8).
const follows = ({ session }: SigningIn) =>
  session?.state === "starting" ||
  session?.state === "verifying" ||
  (session?.state === "waitingForCode" &&
    (!session.takesCode ||
      (!!session.expiresAt && Date.parse(session.expiresAt) <= Date.now())));

// Holds the accounts and the sign-ins under way for every screen under
// it, so the line in a chat and the row in Settings are one sign-in.
export function AccountsProvider({
  core,
  children,
}: {
  core: Core;
  children: ReactNode;
}) {
  const place = useContext(PlaceStateContext);
  const botsHere = useBotsHere();
  // Claude's switch is settled as the app starts, not only when its
  // screen opens: no bot moves on until it is.
  useEffect(() => {
    const switching = core.accountSwitching;
    if (switching && botsHere)
      void settledSwitches(switching).catch(console.error);
  }, [core, place, botsHere]);
  const [engines, setEngines] = useState<Record<string, EngineAccounts>>({});
  const [signing, setSigning] = useState<Record<string, SigningIn>>({});
  // The sign-ins as of now, for the calls that outlive a render.
  const latest = useRef(signing);

  const put = useCallback((harness: string, next?: SigningIn) => {
    const all = { ...latest.current };
    if (next) all[harness] = next;
    else delete all[harness];
    latest.current = all;
    setSigning(all);
  }, []);

  // Keeps what a read or a change answered, or why it did not. The
  // screen words a failure; what the daemon said goes to the log.
  const keep = useCallback(
    (
      harness: string,
      call: () => Promise<AccountsAnswer>,
      done: (old?: EngineAccounts) => EngineAccounts,
      broke: (old: EngineAccounts, failure: unknown) => EngineAccounts,
    ) =>
      call().then(
        (answer) =>
          setEngines((old) => ({
            ...old,
            [harness]: { ...done(old[harness]), answer },
          })),
        (failure: unknown) => {
          console.error(failure);
          setEngines((old) => ({
            ...old,
            [harness]: broke(old[harness] ?? {}, failure),
          }));
        },
      ),
    [],
  );
  const change = useCallback<Accounts["change"]>(
    (harness, call) =>
      keep(
        harness,
        call,
        () => ({}),
        (old) => ({ ...old, changeFailed: true }),
      ),
    [keep],
  );
  const { listAccounts } = core;
  const refresh = useCallback(() => {
    for (const { harness } of ENGINES) {
      void keep(
        harness,
        () => listAccounts(harness),
        (old) => ({ changeFailed: old?.changeFailed }),
        (old, failure) => ({ ...old, failure }),
      );
    }
  }, [keep, listAccounts]);
  useEffect(() => {
    refresh();
    const every = setInterval(refresh, ACCOUNTS_EVERY);
    return () => clearInterval(every);
  }, [refresh, place]);

  // The latest attempt of each engine, so that the answer of one given
  // up is not taken back.
  const attempts = useRef<Record<string, number>>({});
  const start = useCallback(
    (harness: string, account: string, wrong: boolean, method?: string) => {
      const attempt = (attempts.current[harness] ?? 0) + 1;
      attempts.current[harness] = attempt;
      const given = () => attempts.current[harness] !== attempt;
      const fresh = { account, method, sent: false, wrong, failed: false };
      const running = latest.current[harness];
      const runs = !wrong && RUNNING.includes(running?.session?.state ?? "");
      put(harness, {
        ...fresh,
        session: wrong ? running?.session : undefined,
        renewing: wrong,
      });
      const cancelRunning = () => core.cancelAccountLogin(harness);
      const begin = () =>
        method
          ? core.startAccountLogin(harness, account, method)
          : core.startAccountLogin(harness, account);
      // The daemon runs one sign-in of an engine (LOGIN-4). A method is
      // asked for first: a daemon that does not have it leaves the one
      // that runs, and any other is busy with it.
      const freed: Promise<unknown> =
        runs && !method ? cancelRunning() : Promise.resolve();
      void freed
        .then(begin)
        // One this page does not hold, as after it was opened again,
        // is ended for the one asked for now.
        // An attempt given up meanwhile ends nothing and starts nothing.
        .then((answer) =>
          answer.state === "busy" && !given()
            ? cancelRunning().then(() => (given() ? answer : begin()))
            : answer,
        )
        .then(
          (answer) => {
            const session = answer.login?.session ?? undefined;
            if (given()) {
              // Cancelled before it had started. A newer attempt ends
              // it by itself.
              if (!latest.current[harness] && session) {
                void cancelRunning().catch(console.error).then(refresh);
              }
              return;
            }
            const older = !!method && answer.state === "daemonOlder";
            if (older && runs && running) {
              put(harness, { ...running, older });
              return;
            }
            put(harness, {
              ...fresh,
              older,
              session,
              failed: answer.state !== "read" || session?.state === "failed",
              notInstalled: answer.login?.state === "notInstalled",
            });
            // A new address after a wrong code waits for the person to
            // ask for it.
            if (!wrong && session?.url) core.openLink(session.url);
          },
          (error: unknown) => {
            console.error(error);
            if (!given()) put(harness, { ...fresh, failed: true });
          },
        );
    },
    [core, put, refresh],
  );
  const cancel = useCallback(
    (harness: string) => {
      const session = latest.current[harness]?.session;
      attempts.current[harness] = (attempts.current[harness] ?? 0) + 1;
      put(harness);
      const ended =
        session && RUNNING.includes(session.state)
          ? core.cancelAccountLogin(harness)
          : Promise.resolve();
      // The accounts are read once the daemon has let the sign-in go.
      void ended.catch(console.error).then(refresh);
    },
    [core, put, refresh],
  );

  // `asked` is the session the answer was asked of. A late one says
  // nothing of the attempt that took its place.
  const take = useCallback(
    (harness: string, asked: string, answer: LoginAnswer) => {
      const current = latest.current[harness];
      const session = answer.login?.session;
      if (!current || current.renewing || current.session?.id !== asked) return;
      if (answer.state === "invalid" && current.sent) {
        put(harness, { ...current, sent: false, wrong: true });
        return;
      }
      if (answer.state !== "read" || !session) {
        put(harness, { ...current, failed: true });
        return;
      }
      // The daemon runs another sign-in now, so this one is gone.
      if (session.id !== asked) {
        put(harness, { ...current, failed: true });
        return;
      }
      if (session.state === "succeeded") {
        put(harness);
        refresh();
      } else if (session.state === "failed" && current.sent) {
        start(harness, current.account, true, current.method);
      } else {
        put(harness, {
          ...current,
          session,
          failed: !RUNNING.includes(session.state),
          notInstalled: answer.login?.state === "notInstalled",
        });
        // A session that took a while to show its address opens it once
        // it does.
        if (session.url && !current.session?.url && !current.wrong) {
          core.openLink(session.url);
        }
      }
    },
    [core, put, refresh, start],
  );

  const following = Object.keys(signing)
    .filter((harness) =>
      RUNNING.includes(signing[harness].session?.state ?? ""),
    )
    .join(" ");
  useEffect(() => {
    if (!following) return;
    const every = setInterval(() => {
      for (const harness of following.split(" ")) {
        const one = latest.current[harness];
        const asked = one?.session?.id;
        if (!asked || !follows(one)) continue;
        void core
          .accountLogin(harness)
          .then((answer) => take(harness, asked, answer), console.error);
      }
    }, FOLLOW_EVERY);
    return () => clearInterval(every);
  }, [following, core, take]);

  const signIn = useCallback(
    (harness: string, account: string, method?: string) =>
      start(
        harness,
        account,
        false,
        (method ?? methodOf(engines[harness]?.answer, account)) || undefined,
      ),
    [engines, start],
  );
  const answerCode = useCallback(
    (harness: string, code: string) => {
      const current = latest.current[harness];
      if (!current?.session || !code) return Promise.resolve(true);
      put(harness, { ...current, sent: true, wrong: false, unsent: false });
      const asked = current.session.id;
      return core.answerAccountLogin(harness, asked, code).then(
        (answer) => {
          take(harness, asked, answer);
          return true;
        },
        (error: unknown) => {
          console.error(error);
          const now = latest.current[harness];
          if (now?.session?.id === asked) {
            put(harness, { ...now, sent: false, unsent: true });
          }
          return false;
        },
      );
    },
    [core, put, take],
  );
  const openAgain = useCallback(
    (harness: string) => {
      const url = latest.current[harness]?.session?.url;
      if (url) core.openLink(url);
    },
    [core],
  );

  const waiting = new Map(
    ENGINES.flatMap(({ harness }) =>
      (engines[harness]?.answer?.accounts ?? [])
        .filter(needsSignIn)
        .flatMap((account) =>
          (account.waitingBots ?? []).map(
            (bot) => [bot, { harness, account: account.id }] as const,
          ),
        ),
    ),
  );
  return (
    <AccountsContext.Provider
      value={{
        engines,
        waiting,
        signing,
        signIn,
        answerCode,
        cancel,
        openAgain,
        change,
        refresh,
      }}
    >
      {children}
    </AccountsContext.Provider>
  );
}

// Opens the browser at the account's sign-in.
export function SignInButton({
  harness,
  account,
  className,
}: {
  harness: string;
  account: string;
  className?: string;
}) {
  const t = useT();
  const { signing, signIn } = useAccounts();
  const one = signing[harness];
  return (
    <Button
      size="sm"
      className={className}
      disabled={one?.account === account && !one.session && !one.failed}
      onClick={() => signIn(harness, account)}
    >
      {t("aiAccounts.signIn")}
    </Button>
  );
}

// Changes a sign-in to Claude under way, by method, to one to a Console
// account, and one to a Console account to the usual one.
export function OtherSignIn({
  method,
  onClick,
  disabled,
}: {
  method?: string;
  onClick: (method: string) => void;
  disabled?: boolean;
}) {
  const t = useT();
  const toConsole = method !== CONSOLE;
  return (
    <div className="flex flex-wrap items-center gap-x-2 self-start text-xs text-muted-foreground">
      <Button
        type="button"
        variant="link"
        size="sm"
        className="h-auto px-0 py-1 text-xs text-muted-foreground"
        disabled={disabled}
        onClick={() => onClick(toConsole ? CONSOLE : USUAL)}
      >
        {t(toConsole ? "aiAccounts.console" : "aiAccounts.subscription")}
      </Button>
      {toConsole && <span>{t("aiAccounts.consoleBilled")}</span>}
    </div>
  );
}

// What an account's sign-in still asks of the person, under its row:
// nothing until one is under way.
export function SignInStep({
  harness,
  account,
  className,
}: {
  harness: string;
  account: string;
  className?: string;
}) {
  const t = useT();
  const { signing, signIn, answerCode, openAgain, cancel } = useAccounts();
  const [code, setCode] = useState("");
  // It is typed into this window alone, and is given to no other.
  useBusyHands(code !== "");
  const one = signing[harness];
  // That a sign-in expired is not said again once this is left.
  const expired = one?.account === account && one.session?.state === "expired";
  const leave = useRef<() => void>(undefined);
  useEffect(() => {
    leave.current = expired ? () => cancel(harness) : undefined;
  });
  useEffect(() => () => leave.current?.(), []);
  if (one?.account !== account) return null;
  const { session, wrong, failed, unsent, renewing } = one;
  const waits = !failed && session?.state === "waitingForCode";
  // A Claude Code too old for the sign-in is said as a chat says it,
  // with what to do.
  const old = harness === ADDS && failed && session?.reason === "unsupported";
  const why = one.older
    ? "aiAccounts.consoleOlder"
    : failed
      ? session?.state === "expired"
        ? "claude.timedOut"
        : session?.reason === "unsupported"
          ? "aiAccounts.signInUnsupported"
          : "aiAccounts.signInFailed"
      : unsent
        ? "aiAccounts.codeNotSent"
        : "aiAccounts.wrongCode";
  // The place of the help page that answers the line drawn.
  const shown = wrong || failed || unsent;
  const helped =
    !shown || (failed && one.notInstalled)
      ? undefined
      : why === "aiAccounts.signInFailed"
        ? HELP.signIn
        : why === "aiAccounts.wrongCode"
          ? HELP.signInCode
          : undefined;
  const giveUp = (
    <Button
      variant="ghost"
      size="sm"
      className="ml-auto"
      onClick={() => cancel(harness)}
    >
      {t("aiAccounts.cancel")}
    </Button>
  );
  const send = (value: string) => {
    // The field forgets the code as it is sent, and has it back where
    // it did not arrive.
    setCode("");
    void answerCode(harness, value.trim()).then((arrived) => {
      if (!arrived) setCode(value.trim());
    });
  };
  return (
    <div
      className={className}
      // Escape gives up the sign-in the keyboard is in, and no other.
      // One that ends an input method's composition is not for it.
      onKeyDown={(event) => {
        if (
          event.key === "Escape" &&
          !event.defaultPrevented &&
          !event.nativeEvent.isComposing
        ) {
          cancel(harness);
        }
      }}
    >
      {waits && (
        <div className="flex flex-wrap items-center gap-2">
          {session.userCode && (
            <span className="font-mono text-sm font-semibold">
              {session.userCode}
            </span>
          )}
          {session.takesCode && (
            <form
              className="min-w-48 flex-1"
              onSubmit={(event) => {
                event.preventDefault();
                send(code);
              }}
            >
              <Input
                aria-label={t("aiAccounts.code")}
                placeholder={t("aiAccounts.code")}
                aria-invalid={wrong}
                value={code}
                autoComplete="off"
                spellCheck={false}
                onChange={(event) => setCode(event.target.value)}
                onPaste={(event) => {
                  event.preventDefault();
                  send(event.clipboardData.getData("text"));
                }}
              />
            </form>
          )}
          {session.url && (
            <Button
              variant={wrong ? "default" : "ghost"}
              size="sm"
              disabled={renewing}
              onClick={() => openAgain(harness)}
            >
              {t("aiAccounts.openAgain")}
            </Button>
          )}
          {session.url && <CopyAddress url={session.url} />}
          {/* Codex's sign-in in the browser shows no code and takes none. */}
          {harness === "codex" && !session.userCode && !session.takesCode && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => signIn(harness, account, CODE)}
            >
              {t("aiAccounts.useCode")}
            </Button>
          )}
          {giveUp}
        </div>
      )}
      {waits && harness === ADDS && (
        <OtherSignIn
          method={one.method}
          onClick={(method) => signIn(harness, account, method)}
        />
      )}
      {waits && one.older && (
        <p role="alert" className="text-sm text-destructive">
          {t("aiAccounts.consoleOlder")}
        </p>
      )}
      {old && <UpdateNeeded />}
      {(!waits || wrong || unsent) && (
        <div className="flex items-center gap-2">
          {shown && (
            <p role="alert" className="text-sm text-destructive">
              {failed && one.notInstalled
                ? t("engine.missingHere", { engine: engineName(harness) })
                : t(why)}
            </p>
          )}
          {helped && <HelpLink place={helped} />}
          {!waits && giveUp}
        </div>
      )}
    </div>
  );
}

// What a chat shows in the sign-in's place while the Claude Code of this
// PC is too old for one.
export function UpdateNeeded() {
  const t = useT();
  return (
    <section
      aria-label={t("aiAccounts.old")}
      className="flex w-full max-w-md flex-col gap-1 rounded-xl border bg-card px-4 py-3 text-sm"
    >
      <p className="font-semibold">{t("aiAccounts.old")}</p>
      <p className="text-muted-foreground">{t("aiAccounts.oldHow")}</p>
    </section>
  );
}

// The one line a chat shows while its bot waits for a sign-in. Where the
// daemon names no account it waits at, elsewhere opens the sign-in to
// Claude.
export function SignInNeeded({
  bot,
  elsewhere,
}: {
  bot: string;
  elsewhere?: () => void;
}) {
  const t = useT();
  const one = useAccounts().waiting.get(bot);
  if (!one && !elsewhere) return null;
  const engine = engineName(one?.harness ?? ADDS);
  return (
    <section
      aria-label={t("aiAccounts.needed", { engine })}
      className="flex w-full max-w-md flex-col gap-2 rounded-xl border bg-card px-4 py-3"
    >
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm font-semibold">
          {t("aiAccounts.needed", { engine })}
        </p>
        {one ? (
          <SignInButton
            harness={one.harness}
            account={one.account}
            className={SIGN_IN}
          />
        ) : (
          <Button size="sm" className={SIGN_IN} onClick={elsewhere}>
            {t("aiAccounts.signIn")}
          </Button>
        )}
      </div>
      {one && <SignInStep harness={one.harness} account={one.account} />}
    </section>
  );
}
