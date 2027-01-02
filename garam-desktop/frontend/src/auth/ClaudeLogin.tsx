import { useBusyHands } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  type FormEvent,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useState,
} from "react";

import { CONSOLE, DEFAULT_ACCOUNT, methodOf, NEW_ACCOUNT } from "./accounts";
import { EngineInstall } from "./EngineInstall";
import { engineCard } from "../engines/card";
import { InstallOrGet } from "../engines/InstallOrGet";
import { CloudComing } from "./CloudComing";
import { useDaemonRead } from "../lib/useDaemonRead";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { PlaceStateContext } from "../computer/PlaceState";
import {
  AccountsState,
  type Core,
  type Login,
  type LoginAnswer,
  type LoginSession,
} from "../core/place";
import { failedSignIn } from "./accounts";
import { OtherSignIn } from "./SignIns";
import { CopyAddress } from "./CopyAddress";

// How often a sign-in the daemon is still working on is read again.
const FOLLOW_EVERY = 2_000;

const RUNNING = ["starting", "waitingForCode", "verifying"];

const running = (session?: LoginSession) =>
  session !== undefined && RUNNING.includes(session.state);

// Why the step cannot run on this PC, by the core's answer.
const UNAVAILABLE: Partial<Record<LoginAnswer["state"], Word>> = {
  daemonOlder: "claude.daemonOlder",
  none: "claude.none",
  forbidden: "claude.forbidden",
};

// What the daemon's refusal of a start or a code means to the person.
const REFUSALS: Partial<Record<LoginAnswer["state"], Word>> = {
  busy: "claude.busy",
  notWaiting: "claude.notWaiting",
  invalid: "claude.invalid",
};

// The same of a start with the method CONSOLE.
const CONSOLE_REFUSALS: typeof REFUSALS = {
  ...REFUSALS,
  daemonOlder: "aiAccounts.consoleOlder",
};

// The step that signs the PC's bots in to Claude: an account of the
// person's AI accounts, or, where a bot is being made, the choice of this
// PC's login or another account's. The code the person pastes lives in this component's state
// until it is sent, and nowhere after: Claude Code writes the login
// into its own folder, and neither the app nor the daemon reads it.
export function ClaudeLogin({
  core,
  choose,
  always,
  checked,
}: {
  core: Core;
  // Given where a bot is being made: told whether the daemon holds no
  // usable login, which the new bot would wait for.
  choose?: (needsSignIn: boolean) => void;
  // Shown as an account of the person's AI accounts, whatever state it
  // is in.
  always?: boolean;
  // Told once the person had the PC's login read again after an
  // install, so what else depends on it is read again too.
  checked?: () => void;
}) {
  const t = useT();
  const place = useContext(PlaceStateContext);
  const [answer, setAnswer] = useState<LoginAnswer>();
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [code, setCode] = useState("");
  // It is typed into this window alone, and is given to no other.
  useBusyHands(code !== "");
  // Why the daemon refused the latest start or code.
  const [refusal, setRefusal] = useState<string>();
  // Whether another account was chosen over the PC's login.
  const [another, setAnother] = useState(false);
  // Whether the place keeps further Claude accounts, which a sign-in
  // with another account adds to this PC's login instead of replacing it.
  const [adds, setAdds] = useState(false);
  // How this PC's login was signed in to, and how the person chose to sign
  // in here instead, by the link: a new try goes on the same way.
  const [before, setBefore] = useState<string>();
  const [chosen, setChosen] = useState<string>();

  const read = useCallback(
    () =>
      core.login().then(
        (next) => {
          setAnswer(next);
          setFailure(undefined);
        },
        (error: unknown) => {
          setFailure(message(error, t));
          return false;
        },
      ),
    [core, t],
  );
  // Read again as the service comes and goes.
  const readAsShown = useCallback(() => read(), [read, place]);
  useDaemonRead(readAsShown);

  useEffect(() => {
    if (!choose) return;
    void core.listAccounts("claude-code").then(
      (accounts) => {
        setAdds(accounts.state === AccountsState.AccountsRead);
        setBefore(methodOf(accounts, DEFAULT_ACCOUNT));
      },
      () => setAdds(false),
    );
  }, [core, choose, place]);

  const login =
    answer?.state === "read" ? (answer.login ?? undefined) : undefined;
  const session = login?.session ?? undefined;
  // That a sign-in expired is said where it was seen running, not by a
  // screen opened afterwards, to which the daemon still answers it.
  const [ran, setRan] = useState<string>();
  if (running(session) && session!.id !== ran) setRan(session!.id);
  const told =
    session?.state === "expired" && session.id !== ran ? undefined : session;
  const needsSignIn =
    login?.state === "missing" ||
    login?.state === "expired" ||
    login?.state === "notInstalled";
  useEffect(() => choose?.(needsSignIn), [choose, needsSignIn]);
  // A sign-in that went through is now this PC's login.
  useEffect(() => {
    if (session?.state !== "succeeded") return;
    setAnother(false);
    setChosen(undefined);
  }, [session?.state]);
  const following =
    session?.state === "starting" || session?.state === "verifying";
  useEffect(() => {
    if (!following) return;
    const timer = setInterval(() => void read(), FOLLOW_EVERY);
    return () => clearInterval(timer);
  }, [following, read]);

  const act = (call: () => Promise<LoginAnswer>, refusals = REFUSALS) => {
    setBusy(true);
    setFailure(undefined);
    setRefusal(undefined);
    return call()
      .then((next) => {
        const refused = refusals[next.state];
        if (refused) {
          // The login itself is unchanged: read it as it now is.
          setRefusal(t(refused));
          void read();
        } else {
          setAnswer(next);
        }
        return next;
      })
      .catch((error: unknown) => {
        setFailure(message(error, t));
        return undefined;
      })
      .finally(() => setBusy(false));
  };
  // The account a sign-in is of: this PC's login, or one beside it.
  const account = choose && adds && another ? NEW_ACCOUNT : DEFAULT_ACCOUNT;
  const method = chosen ?? (account === DEFAULT_ACCOUNT ? before : undefined);
  const begin = (
    call: () => Promise<LoginAnswer>,
    refusals?: typeof REFUSALS,
  ) =>
    act(call, refusals).then((next) => {
      const url = next?.state === "read" && next.login?.session?.url;
      if (url) core.openLink(url);
      return next?.state === "read";
    });
  const startUsual = () =>
    account === NEW_ACCOUNT
      ? core.startAccountLogin("claude-code", account)
      : core.startLogin();
  // The daemon runs one session. It is asked for the new one first, since a
  // daemon that is too old for it leaves the one that runs.
  const startConsole = async () => {
    const ask = () => core.startAccountLogin("claude-code", account, CONSOLE);
    const asked = await ask();
    if (asked.state !== "busy" || !running(session)) return asked;
    await core.cancelLogin();
    return ask();
  };
  const start = () =>
    void (method === CONSOLE
      ? begin(startConsole, CONSOLE_REFUSALS)
      : begin(startUsual));
  const change = (to: string) =>
    void (
      to === CONSOLE
        ? begin(startConsole, CONSOLE_REFUSALS)
        : begin(async () => {
            await core.cancelLogin();
            return startUsual();
          })
    ).then((started) => {
      if (started) setChosen(to);
    });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const pasted = code.trim();
    // The field forgets the code before it is sent.
    setCode("");
    if (!session || !pasted) return;
    void act(() => core.answerLogin(session.id, pasted));
  };
  const cancel = () => void act(core.cancelLogin);

  const Frame = always ? Account : Choice;
  if (answer === undefined || answer.state !== "read") {
    const why = answer && UNAVAILABLE[answer.state];
    if (!why && !failure) return null;
    return (
      <Frame>
        <p className="text-sm text-muted-foreground">
          {why ? t(why) : failure}
        </p>
      </Frame>
    );
  }
  const signedIn = login?.state === "loggedIn";

  const signIn = (
    <Button
      type="button"
      className="self-start"
      onClick={start}
      disabled={busy}
    >
      {busy
        ? t("claude.starting")
        : always && signedIn
          ? t("claude.signInAgain")
          : t("claude.signIn")}
    </Button>
  );
  if (login?.state === "notInstalled") {
    return (
      <Frame>
        <InstallOrGet
          port={core}
          harness="claude-code"
          onInstalled={() => void read().then(checked)}
          frame={engineCard}
          install={
            <EngineInstall
              openLink={core.openLink}
              about={t("claude.notInstalled")}
              onCheck={() => read().then(checked)}
            />
          }
        />
      </Frame>
    );
  }
  return (
    <Frame>
      <CloudComing core={core} />
      {choose && signedIn && !running(session) ? (
        <fieldset className="flex flex-col gap-2 text-sm">
          <legend className="sr-only">{t("claude.account")}</legend>
          <label className="flex items-center gap-2">
            <input
              type="radio"
              checked={!another}
              onChange={() => setAnother(false)}
              className="accent-primary"
            />
            {t("claude.usePc")}
            {login?.account && (
              <span className="text-muted-foreground">{login.account}</span>
            )}
          </label>
          <label className="flex items-center gap-2">
            <input
              type="radio"
              checked={another}
              onChange={() => setAnother(true)}
              className="accent-primary"
            />
            {t("claude.another")}
          </label>
          {another && (
            <>
              {told && sessionWords(t, told) && (
                <Status login={{ ...login!, session: told }} />
              )}
              {signIn}
            </>
          )}
        </fieldset>
      ) : (
        login && <Status login={{ ...login, session: told ?? null }} />
      )}
      {session?.state === "waitingForCode" ? (
        <>
          {/* A session that takes no code — such as LOGIN-10's device
              sign-in — is finished in the browser. Only a session that
              takes a pasted code is given the code field; one that
              carries no takesCode takes none. */}
          {session.takesCode ? (
            <>
              <p className="text-sm">{t("claude.pasteCode")}</p>
              <form
                onSubmit={submit}
                className="flex flex-wrap items-end gap-2"
              >
                <label className="flex min-w-64 flex-1 flex-col gap-1 text-xs font-semibold">
                  {t("claude.code")}
                  <Input
                    value={code}
                    onChange={(event) => setCode(event.target.value)}
                    autoComplete="off"
                    spellCheck={false}
                    className="font-normal"
                  />
                </label>
                <Button type="submit" disabled={busy || !code.trim()}>
                  {busy ? t("claude.checking") : t("claude.submit")}
                </Button>
              </form>
            </>
          ) : (
            <p className="text-sm">{t("claude.finishInBrowser")}</p>
          )}
          <div className="flex flex-wrap gap-2">
            {session.url && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => core.openLink(session.url!)}
              >
                {t("claude.openAgain")}
              </Button>
            )}
            {session.url && <CopyAddress url={session.url} />}
            <Button variant="ghost" size="sm" onClick={cancel} disabled={busy}>
              {t("claude.cancel")}
            </Button>
          </div>
          <OtherSignIn method={method} onClick={change} disabled={busy} />
        </>
      ) : running(session) ? (
        <Button variant="ghost" size="sm" onClick={cancel} disabled={busy}>
          {t("claude.cancel")}
        </Button>
      ) : (
        (!signedIn || always) && signIn
      )}
      {refusal && (
        <p role="alert" className="text-sm text-danger">
          {refusal}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-sm text-danger">
          {failure}
        </p>
      )}
    </Frame>
  );
}

// The step as part of the card a bot is made with.
function Choice({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <section aria-label={t("claude.login")} className="flex flex-col gap-2">
      <h2 className="text-sm font-medium">{t("claude.login")}</h2>
      {children}
      <p className="text-xs text-muted-foreground">{t("claude.shared")}</p>
    </section>
  );
}

// The step as an account in Settings: its name and where it stands.
function Account({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <section
      aria-label={t("claude.name")}
      className="flex flex-col gap-2 rounded-xl border bg-card px-4 py-3"
    >
      <h2 className="text-sm font-semibold">{t("claude.name")}</h2>
      {children}
    </section>
  );
}

// The words of the login and its latest sign-in, as the daemon answers.
function Status({ login }: { login: Login }) {
  const t = useT();
  const { session } = login;
  return (
    <p role="status" className="text-sm">
      {sessionWords(t, session ?? undefined) ?? loginWords(t, login)}
    </p>
  );
}

function sessionWords(
  t: ReturnType<typeof useT>,
  session?: LoginSession,
): string | undefined {
  switch (session?.state) {
    case "starting":
      return t("claude.sessionStarting");
    case "verifying":
      return t("claude.verifying");
    case "failed":
      return t(failedSignIn(session));
    case "cancelled":
      return t("claude.cancelled");
    case "expired":
      return t("claude.expiredSession");
    default:
      return undefined;
  }
}

// A login the daemon could not check is said plainly: its message is
// the daemon's own account of how it checks, not a reason to act on.
function loginWords(
  t: ReturnType<typeof useT>,
  { state, account }: Login,
): string {
  switch (state) {
    case "loggedIn":
      return account
        ? t("claude.signedInAs", { account })
        : t("claude.signedIn");
    case "missing":
      return t("claude.missing");
    case "expired":
      return t("claude.expired");
    default:
      return t("claude.uncheckedPlain");
  }
}
