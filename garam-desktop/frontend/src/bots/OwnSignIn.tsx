import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useBusyHands } from "@garam/design/hooks/use-handed";
import { type FormEvent, useEffect, useRef, useState } from "react";

import { failedSignIn } from "../auth/accounts";
import { useT } from "../i18n";
import { type Core, type LoginAnswer, LoginState } from "../core/place";
import { message } from "../lib/message";

// How often a sign-in the daemon is still working on is read again.
const FOLLOW_EVERY = 2_000;
const CLAUDE = "claude-code";

// Signs in the login that is one bot's alone (ADR-0451 decision 9). The
// session is the harness's one, so it is followed by its id. The code
// pasted lives here until it is sent, and the login stays at the daemon.
export function OwnSignIn({
  core,
  bot,
  done,
}: {
  core: Pick<
    Core,
    | "startOwnLogin"
    | "accountLogin"
    | "answerAccountLogin"
    | "cancelAccountLogin"
    | "openLink"
  >;
  bot: string;
  // The sign-in succeeded.
  done: () => void;
}) {
  const t = useT();
  const [id, setId] = useState<string>();
  const [answer, setAnswer] = useState<LoginAnswer>();
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  useBusyHands(code !== "");

  const session =
    id !== undefined && answer?.login?.session?.id === id
      ? answer.login.session
      : undefined;
  const fail = (error: unknown) => setFailure(message(error, t));
  const run = (call: Promise<LoginAnswer>) => {
    setBusy(true);
    setFailure(undefined);
    return call.then(setAnswer, fail).finally(() => setBusy(false));
  };
  const start = () => {
    setBusy(true);
    setFailure(undefined);
    core
      .startOwnLogin(bot)
      .then((next) => {
        setAnswer(next);
        if (next.state !== LoginState.LoginRead) {
          setFailure(next.detail);
          return;
        }
        setId(next.login?.session?.id);
        const url = next.login?.session?.url;
        if (url) core.openLink(url);
      }, fail)
      .finally(() => setBusy(false));
  };

  const following =
    session?.state === "starting" || session?.state === "verifying";
  useEffect(() => {
    if (!following) return;
    const timer = setInterval(
      () => void core.accountLogin(CLAUDE).then(setAnswer, () => {}),
      FOLLOW_EVERY,
    );
    return () => clearInterval(timer);
  }, [core, following]);
  // A sign-in left unfinished is ended, so that it leaves no login.
  const unfinished = useRef(false);
  unfinished.current =
    id !== undefined &&
    session?.state !== "succeeded" &&
    session?.state !== "failed";
  useEffect(
    () => () => {
      if (unfinished.current) {
        void core.cancelAccountLogin(CLAUDE).catch(() => {});
      }
    },
    [core],
  );
  const succeeded = session?.state === "succeeded";
  useEffect(() => {
    if (succeeded) done();
    // Once for the session that succeeded.
  }, [succeeded]);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const pasted = code.trim();
    // The field forgets the code before it is sent.
    setCode("");
    if (session && pasted) {
      void run(core.answerAccountLogin(CLAUDE, session.id, pasted));
    }
  };
  if (session?.state === "waitingForCode") {
    return (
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
          {t("claude.submit")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          disabled={busy}
          onClick={() => void run(core.cancelAccountLogin(CLAUDE))}
        >
          {t("claude.cancel")}
        </Button>
      </form>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      {session?.state === "failed" && (
        <p role="status">{t(failedSignIn(session))}</p>
      )}
      {failure && (
        <p role="alert" className="text-danger">
          {failure}
        </p>
      )}
      <Button
        type="button"
        className="self-start"
        disabled={busy || following}
        onClick={start}
      >
        {busy || following ? t("claude.starting") : t("claude.signIn")}
      </Button>
    </div>
  );
}
