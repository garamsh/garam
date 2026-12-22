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

import { NEW_ACCOUNT } from "./AccountSignIn";
import { ClaudeInstall } from "./ClaudeInstall";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { PlaceStateContext } from "./PlaceState";
import {
  AccountsState,
  type Core,
  type Login,
  type LoginAnswer,
  type LoginSession,
} from "./place";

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

// The step that signs the PC's bots in to Claude. It shows where the
// login needs a sign-in, or where a bot waits for one; where a bot is
// being made it always shows, and offers this PC's login or another
// account's. The code the person pastes lives in this component's state
// until it is sent, and nowhere after: Claude Code writes the login
// into its own folder, and neither the app nor the daemon reads it.
export function ClaudeLogin({
  core,
  waiting,
  choose,
  always,
  checked,
}: {
  core: Core;
  // A bot reports it waits for its model (WaitingForGateway).
  waiting: boolean;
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
  // Whether a sign-in ran from this step, so its end is shown.
  const [ran, setRan] = useState(false);
  // Why the daemon refused the latest start or code.
  const [refusal, setRefusal] = useState<string>();
  // Whether another account was chosen over the PC's login.
  const [another, setAnother] = useState(false);
  // Whether the place keeps further Claude accounts, which a sign-in
  // with another account adds to this PC's login instead of replacing it.
  const [adds, setAdds] = useState(false);

  const read = useCallback(
    () =>
      core.login().then(
        (next) => {
          setAnswer(next);
          setFailure(undefined);
        },
        (error: unknown) => setFailure(message(error, t)),
      ),
    [core, t],
  );
  useEffect(() => {
    void read();
  }, [read, waiting, place]);

  useEffect(() => {
    if (!choose) return;
    void core.listAccounts("claude-code").then(
      (accounts) => setAdds(accounts.state === AccountsState.AccountsRead),
      () => setAdds(false),
    );
  }, [core, choose, place]);

  const login =
    answer?.state === "read" ? (answer.login ?? undefined) : undefined;
  const session = login?.session ?? undefined;
  const needsSignIn =
    login?.state === "missing" ||
    login?.state === "expired" ||
    login?.state === "notInstalled";
  useEffect(() => choose?.(needsSignIn), [choose, needsSignIn]);
  // A sign-in that went through is now this PC's login.
  useEffect(() => {
    if (session?.state === "succeeded") setAnother(false);
  }, [session?.state]);
  const following =
    session?.state === "starting" || session?.state === "verifying";
  useEffect(() => {
    if (!following) return;
    const timer = setInterval(() => void read(), FOLLOW_EVERY);
    return () => clearInterval(timer);
  }, [following, read]);

  const act = (call: () => Promise<LoginAnswer>) => {
    setBusy(true);
    setFailure(undefined);
    setRefusal(undefined);
    setRan(true);
    return call()
      .then((next) => {
        const refused = REFUSALS[next.state];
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
  const start = () =>
    void act(
      choose && adds && another
        ? () => core.startAccountLogin("claude-code", NEW_ACCOUNT)
        : core.startLogin,
    ).then((next) => {
      const url = next?.state === "read" && next.login?.session?.url;
      if (url) core.openLink(url);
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

  const Frame = always ? Account : choose ? Choice : Step;
  if (answer === undefined || answer.state !== "read") {
    if (!waiting && !choose && !always) return null;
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
  if (!choose && !always && signedIn && !running(session) && !ran && !waiting)
    return null;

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
        <ClaudeInstall
          openLink={core.openLink}
          about={t("claude.notInstalled")}
          onCheck={() => void read().then(checked)}
        />
      </Frame>
    );
  }
  return (
    <Frame>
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
              {session && sessionWords(t, session) && <Status login={login!} />}
              {signIn}
            </>
          )}
        </fieldset>
      ) : (
        login && <Status login={login} />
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
            <Button variant="ghost" size="sm" onClick={cancel} disabled={busy}>
              {t("claude.cancel")}
            </Button>
          </div>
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

function Step({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <section
      aria-label={t("claude.step")}
      className="flex flex-col gap-2 rounded-xl border bg-card px-4 py-3"
    >
      <h2 className="text-sm font-semibold">{t("claude.step")}</h2>
      <p className="text-xs text-muted-foreground">{t("claude.stepAbout")}</p>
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
      {session?.message ? ` ${session.message}` : ""}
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
      return t("claude.failed");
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
