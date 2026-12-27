import { useBusyHands } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { type FormEvent, useCallback, useEffect, useState } from "react";

import { useT } from "../i18n";
import type { Participant } from "../core/hub";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import {
  type Core,
  type LoginAnswer,
  type LoginSession,
  LoginState,
} from "../core/place";
import { failedSignIn } from "../auth/accounts";

// How often a sign-in the daemon is still working on, and a workspace
// that does not run yet, are read again.
const FOLLOW_EVERY = 2_000;
const WORKSPACE_EVERY = 3_000;

// Why the step cannot run on this PC, by the core's answer.
const UNAVAILABLE: Partial<Record<LoginAnswer["state"], Word>> = {
  [LoginState.LoginDaemonOlder]: "claude.daemonOlder",
  [LoginState.LoginNone]: "claude.none",
  [LoginState.LoginForbidden]: "claude.forbidden",
  [LoginState.LoginBusy]: "claude.busy",
  [LoginState.LoginNotWaiting]: "claude.notWaiting",
  [LoginState.LoginInvalid]: "claude.invalid",
};

// The step that signs a bot in to Claude inside its own workspace, which a
// container bot works in. It follows the bot's making: the person
// opens the address Claude shows, pastes the code it gives, and is told
// the result. The code lives in this component's state until it is sent;
// the login stays in the bot's workspace and the app never holds it.
export function BotWorkspaceSignIn({
  core,
  bot,
  done,
}: {
  core: Core;
  bot: Participant;
  // Leaves the step, signed in or not; the sign-in can be made later.
  done: () => void;
}) {
  const t = useT();
  const [answer, setAnswer] = useState<LoginAnswer>();
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [started, setStarted] = useState(false);
  const [code, setCode] = useState("");
  // It is typed into this window alone, and is given to no other.
  useBusyHands(code !== "");

  const login =
    answer?.state === LoginState.LoginRead ? answer.login : undefined;
  const session = ownSession(login, bot.id);
  const notReady = answer?.state === LoginState.LoginNotReady;

  const start = useCallback(() => {
    setBusy(true);
    setFailure(undefined);
    return core
      .startBotLogin(bot.id)
      .then((next) => {
        setAnswer(next);
        const url =
          next.state === LoginState.LoginRead &&
          ownSession(next.login, bot.id)?.url;
        if (url) core.openLink(url);
      })
      .catch((error: unknown) => setFailure(message(error)))
      .finally(() => setBusy(false));
  }, [core, bot.id]);

  // The bot's workspace may still be starting: ask again until it runs.
  useEffect(() => {
    if (!started || !notReady) return;
    const timer = setTimeout(() => void start(), WORKSPACE_EVERY);
    return () => clearTimeout(timer);
  }, [started, notReady, start]);

  const following =
    session?.state === "starting" || session?.state === "verifying";
  useEffect(() => {
    if (!following) return;
    const timer = setInterval(
      () =>
        void core
          .login()
          .then(setAnswer, (error: unknown) => setFailure(message(error))),
      FOLLOW_EVERY,
    );
    return () => clearInterval(timer);
  }, [core, following]);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const pasted = code.trim();
    // The field forgets the code before it is sent.
    setCode("");
    if (!session || !pasted) return;
    setBusy(true);
    setFailure(undefined);
    void core
      .answerLogin(session.id, pasted)
      .then(setAnswer)
      .catch((error: unknown) => setFailure(message(error)))
      .finally(() => setBusy(false));
  };
  const cancel = () => {
    setBusy(true);
    void core
      .cancelBotLogin(bot.id)
      .then(setAnswer)
      .catch((error: unknown) => setFailure(message(error)))
      .finally(() => setBusy(false));
  };

  const unavailable = answer && UNAVAILABLE[answer.state];
  const signedIn = session?.state === "succeeded";
  const words = sessionWords(session);
  return (
    <section
      aria-label={t("botSignIn.title", { bot: bot.name })}
      className="flex flex-col gap-3 pt-2"
    >
      <h1 className="screen-title">
        {t("botSignIn.title", { bot: bot.name })}
      </h1>
      <p className="text-sm text-muted-foreground">
        {t("botSignIn.about", { bot: bot.name })}
      </p>
      {signedIn ? (
        <p role="status" className="text-sm">
          {t("botSignIn.signedIn", { bot: bot.name })}
        </p>
      ) : session?.state === "waitingForCode" ? (
        <>
          <p className="text-sm">{t("claude.pasteCode")}</p>
          <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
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
      ) : (
        <>
          {notReady && (
            <p role="status" className="text-sm">
              {t("botSignIn.waiting", { bot: bot.name })}
            </p>
          )}
          {words && (
            <p role="status" className="text-sm">
              {t(words)}
            </p>
          )}
          {!following && !notReady && (
            <Button
              type="button"
              className="self-start"
              disabled={busy}
              onClick={() => {
                setStarted(true);
                void start();
              }}
            >
              {busy ? t("claude.starting") : t("claude.signIn")}
            </Button>
          )}
        </>
      )}
      {unavailable && (
        <p role="alert" className="text-sm text-danger">
          {t(unavailable)}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-sm text-danger">
          {failure}
        </p>
      )}
      <div className="flex justify-end">
        <Button
          type="button"
          variant={signedIn ? "default" : "outline"}
          onClick={done}
        >
          {signedIn ? t("botSignIn.continue") : t("botSignIn.later")}
        </Button>
      </div>
    </section>
  );
}

// The session of bot alone, which the login lists by bot while another bot signs in beside it
// (LOGIN-12, since 0.16.0); a daemon of an earlier release shows the one `session` alone.
function ownSession(
  login: LoginAnswer["login"],
  bot: string,
): LoginSession | undefined {
  return (
    login?.botSessions?.find((listed) => listed.bot === bot) ??
    (login?.session?.bot === bot ? login.session : undefined)
  );
}

function sessionWords(session?: LoginSession): Word | undefined {
  switch (session?.state) {
    case "starting":
      return "claude.sessionStarting";
    case "verifying":
      return "claude.verifying";
    case "failed":
      return failedSignIn(session);
    case "cancelled":
      return "claude.cancelled";
    case "expired":
      return "claude.expiredSession";
    default:
      return undefined;
  }
}
