import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  type FormEvent,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { type Core, type LoginAnswer, type LoginSession } from "./place";

// How often a sign-in the daemon is still working on is read again.
const FOLLOW_EVERY = 2_000;

// The account a sign-in adds.
export const NEW_ACCOUNT = "new";

const RUNNING = ["starting", "waitingForCode", "verifying"];

// Why the daemon cannot run the sign-in, or refused it, by its answer.
const WHY: Partial<Record<LoginAnswer["state"], Word>> = {
  daemonOlder: "accountSignIn.daemonOlder",
  none: "accountSignIn.none",
  forbidden: "accountSignIn.forbidden",
  busy: "accountSignIn.busy",
  notWaiting: "accountSignIn.notWaiting",
  invalid: "accountSignIn.invalid",
};

// The words of a session that has ended, or is being checked.
const STATES: Partial<Record<string, Word>> = {
  starting: "accountSignIn.starting",
  verifying: "accountSignIn.verifying",
  succeeded: "accountSignIn.succeeded",
  failed: "accountSignIn.failed",
  cancelled: "accountSignIn.cancelled",
  expired: "accountSignIn.expired",
};

// One sign-in of an engine's account: a further one (account is "new")
// or one signed in again (its id). It starts the daemon's session as it
// opens, shows the address the person signs in at, and its one-time
// code where the engine's sign-in is a device sign-in, or asks for the
// code the sign-in page shows. The code lives in this component's state
// until it is sent, and nowhere after.
export function AccountSignIn({
  core,
  harness,
  account,
  onSignedIn,
  onClose,
}: {
  core: Core;
  harness: string;
  account: string;
  // Told when the session succeeded, for the list to be read again.
  onSignedIn: () => void;
  onClose: () => void;
}) {
  const t = useT();
  const [session, setSession] = useState<LoginSession>();
  const [why, setWhy] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [code, setCode] = useState("");

  const take = useCallback(
    (answer: LoginAnswer) => {
      const refused = WHY[answer.state];
      if (refused) {
        setWhy(t(refused));
        return;
      }
      setWhy(undefined);
      setSession(answer.login?.session ?? undefined);
    },
    [t],
  );
  const call = useCallback(
    (run: () => Promise<LoginAnswer>) => {
      setBusy(true);
      setFailure(undefined);
      return run()
        .then(take, (error: unknown) => setFailure(message(error)))
        .finally(() => setBusy(false));
    },
    [take],
  );

  // The session starts as the panel opens, once.
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void call(() => core.startAccountLogin(harness, account));
  }, [call, core, harness, account]);

  // The address opens in the system's browser as it first arrives.
  const opened = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (session?.url && opened.current !== session.id) {
      opened.current = session.id;
      core.openLink(session.url);
    }
  }, [core, session?.id, session?.url]);

  const running = session !== undefined && RUNNING.includes(session.state);
  // A device sign-in finishes on its own once the person has typed the
  // code at the address; a session still starting or verifying ends by
  // itself too, so each is read again.
  const device = session?.userCode !== undefined && session.userCode !== "";
  const follows =
    session?.state === "starting" ||
    session?.state === "verifying" ||
    (session?.state === "waitingForCode" && device);
  useEffect(() => {
    if (!follows) return;
    const timer = setInterval(
      () => void call(() => core.accountLogin(harness)),
      FOLLOW_EVERY,
    );
    return () => clearInterval(timer);
  }, [follows, call, core, harness]);

  const signed = session?.state === "succeeded";
  useEffect(() => {
    if (signed) onSignedIn();
  }, [signed, onSignedIn]);

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const pasted = code.trim();
    // The field forgets the code before it is sent.
    setCode("");
    if (!session || !pasted) return;
    void call(() => core.answerAccountLogin(harness, session.id, pasted));
  };
  const stop = () => {
    if (running) void call(() => core.cancelAccountLogin(harness));
    onClose();
  };
  const words = session && STATES[session.state];
  return (
    <div
      role="group"
      aria-label={t("accountSignIn.title")}
      className="flex flex-col gap-2 rounded-xl border bg-card px-4 py-3"
    >
      {words && (
        <p role="status" className="text-sm">
          {t(words)}
        </p>
      )}
      {session?.message && (
        <p className="text-sm text-muted-foreground">
          {t("accountSignIn.detail", { message: session.message })}
        </p>
      )}
      {session?.state === "waitingForCode" && (
        <>
          {device ? (
            <p className="text-sm">
              {t("accountSignIn.userCode")}{" "}
              <span className="font-mono font-semibold">
                {session.userCode}
              </span>
            </p>
          ) : (
            <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
              <label className="flex min-w-64 flex-1 flex-col gap-1 text-xs font-semibold">
                {t("accountSignIn.code")}
                <Input
                  value={code}
                  onChange={(event) => setCode(event.target.value)}
                  autoComplete="off"
                  spellCheck={false}
                  className="font-normal"
                />
              </label>
              <Button type="submit" disabled={busy || !code.trim()}>
                {t("accountSignIn.submit")}
              </Button>
            </form>
          )}
          {session.url && (
            <Button
              variant="outline"
              size="sm"
              className="self-start"
              onClick={() => core.openLink(session.url!)}
            >
              {t("accountSignIn.openAgain")}
            </Button>
          )}
        </>
      )}
      {why && (
        <p role="alert" className="text-sm text-destructive">
          {why}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-sm text-destructive">
          {failure}
        </p>
      )}
      <Button
        variant="ghost"
        size="sm"
        className="self-start"
        onClick={stop}
        disabled={busy && !running}
      >
        {running ? t("accountSignIn.cancel") : t("accountSignIn.close")}
      </Button>
    </div>
  );
}
