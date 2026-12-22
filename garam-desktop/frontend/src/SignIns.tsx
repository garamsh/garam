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

import { useT } from "./i18n";
import type { Core, LoginAnswer } from "./place";
import { PlaceStateContext } from "./PlaceState";
import {
  type Accounts,
  ACCOUNTS_EVERY,
  AccountsContext,
  type EngineAccounts,
  engineName,
  ENGINES,
  needsSignIn,
  type SigningIn,
  useAccounts,
} from "./signIns";

// How often a sign-in the daemon is still working on is read again.
const FOLLOW_EVERY = 2_000;

const RUNNING = ["starting", "waitingForCode", "verifying"];

// Whether the daemon ends the session by itself, so it is read again: a
// session that takes no code finishes once the person is done in the
// browser (LOGIN-10).
const follows = (one: SigningIn) =>
  one.session?.state === "starting" ||
  one.session?.state === "verifying" ||
  (one.session?.state === "waitingForCode" && !one.session.takesCode);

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

  const change = useCallback<Accounts["change"]>(
    (harness, call) =>
      call().then(
        (answer) => setEngines((old) => ({ ...old, [harness]: { answer } })),
        (failure: unknown) => {
          // The screen words it; what the daemon said goes to the log.
          console.error(failure);
          setEngines((old) => ({
            ...old,
            [harness]: { ...old[harness], failure },
          }));
        },
      ),
    [],
  );
  const { listAccounts } = core;
  const refresh = useCallback(() => {
    for (const { harness } of ENGINES) {
      void change(harness, () => listAccounts(harness));
    }
  }, [change, listAccounts]);
  useEffect(() => {
    refresh();
    const every = setInterval(refresh, ACCOUNTS_EVERY);
    return () => clearInterval(every);
  }, [refresh, place]);

  const start = useCallback(
    (harness: string, account: string, wrong: boolean) => {
      const fresh = { account, sent: false, wrong, failed: false };
      const running = latest.current[harness];
      put(harness, { ...fresh, session: wrong ? running?.session : undefined });
      // The daemon runs one sign-in of an engine (LOGIN-4).
      const freed =
        !wrong && RUNNING.includes(running?.session?.state ?? "")
          ? core.cancelAccountLogin(harness).then(() => {})
          : Promise.resolve();
      void freed
        .then(() => core.startAccountLogin(harness, account))
        .then(
          (answer) => {
            const session = answer.login?.session ?? undefined;
            put(harness, {
              ...fresh,
              session,
              failed: answer.state !== "read",
            });
            // A new address after a wrong code waits for the person to
            // ask for it.
            if (!wrong && session?.url) core.openLink(session.url);
          },
          (error: unknown) => {
            console.error(error);
            put(harness, { ...fresh, failed: true });
          },
        );
    },
    [core, put],
  );

  const take = useCallback(
    (harness: string, answer: LoginAnswer) => {
      const current = latest.current[harness];
      const session = answer.login?.session;
      if (!current) return;
      if (answer.state === "invalid" && current.sent) {
        put(harness, { ...current, sent: false, wrong: true });
        return;
      }
      if (answer.state !== "read" || !session) {
        put(harness, { ...current, failed: true });
        return;
      }
      if (session.state === "succeeded") {
        put(harness);
        refresh();
      } else if (session.state === "failed" && current.sent) {
        start(harness, current.account, true);
      } else {
        put(harness, {
          ...current,
          session,
          failed: !RUNNING.includes(session.state),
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
    .filter((harness) => follows(signing[harness]))
    .join(" ");
  useEffect(() => {
    if (!following) return;
    const every = setInterval(() => {
      for (const harness of following.split(" ")) {
        void core
          .accountLogin(harness)
          .then((answer) => take(harness, answer), console.error);
      }
    }, FOLLOW_EVERY);
    return () => clearInterval(every);
  }, [following, core, take]);

  const signIn = useCallback(
    (harness: string, account: string) => start(harness, account, false),
    [start],
  );
  const answerCode = useCallback(
    (harness: string, code: string) => {
      const current = latest.current[harness];
      if (!current?.session || !code) return;
      put(harness, { ...current, sent: true, wrong: false });
      void core
        .answerAccountLogin(harness, current.session.id, code)
        .then((answer) => take(harness, answer), console.error);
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
}: {
  harness: string;
  account: string;
}) {
  const t = useT();
  const { signing, signIn } = useAccounts();
  const one = signing[harness];
  return (
    <Button
      size="sm"
      disabled={one?.account === account && !one.session && !one.failed}
      onClick={() => signIn(harness, account)}
    >
      {t("aiAccounts.signIn")}
    </Button>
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
  const { signing, answerCode, openAgain } = useAccounts();
  const [code, setCode] = useState("");
  const one = signing[harness];
  if (one?.account !== account) return null;
  const { session, wrong, failed } = one;
  const send = (value: string) => {
    // The field forgets the code as it is sent.
    setCode("");
    answerCode(harness, value.trim());
  };
  return (
    <div className={className}>
      {!failed && session?.state === "waitingForCode" && (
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
              variant="ghost"
              size="sm"
              onClick={() => openAgain(harness)}
            >
              {t("aiAccounts.openAgain")}
            </Button>
          )}
        </div>
      )}
      {(wrong || failed) && (
        <p role="alert" className="mt-1 text-sm text-destructive">
          {t(failed ? "aiAccounts.signInFailed" : "aiAccounts.wrongCode")}
        </p>
      )}
    </div>
  );
}

// The one line a chat shows while its bot waits for a sign-in.
export function SignInNeeded({ bot }: { bot: string }) {
  const t = useT();
  const one = useAccounts().waiting.get(bot);
  if (!one) return null;
  return (
    <section
      aria-label={t("aiAccounts.needed", { engine: engineName(one.harness) })}
      className="flex w-full max-w-md flex-col gap-2 rounded-xl border bg-card px-4 py-3"
    >
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm font-semibold">
          {t("aiAccounts.needed", { engine: engineName(one.harness) })}
        </p>
        <SignInButton harness={one.harness} account={one.account} />
      </div>
      <SignInStep harness={one.harness} account={one.account} />
    </section>
  );
}
