import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  type FormEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useState,
} from "react";

import { message } from "./message";
import type { Core, Login, LoginAnswer, LoginSession } from "./place";

// How often a sign-in the daemon is still working on is read again.
const FOLLOW_EVERY = 2_000;

const RUNNING = ["starting", "waitingForCode", "verifying"];

const running = (session?: LoginSession) =>
  session !== undefined && RUNNING.includes(session.state);

// Why the step cannot run on this PC, by the core's answer.
const UNAVAILABLE: Partial<Record<LoginAnswer["state"], string>> = {
  daemonOlder:
    "The garam bot service on this PC is too old to sign bots in to Claude. Update it, then come back.",
  none: "The garam bot service on this PC keeps no Claude login: it was started without a login folder.",
  forbidden:
    "The garam bot service on this PC signs bots in to Claude for another account than this one.",
};

// What the daemon's refusal of a start or a code means to the person.
const REFUSALS: Partial<Record<LoginAnswer["state"], string>> = {
  busy: "Another sign-in is running. Finish or cancel it first.",
  notWaiting: "That sign-in no longer takes a code. Start again.",
};

// The step that signs the PC's bots in to Claude. It shows where the
// login needs a sign-in, or where a bot waits for one. The code the
// person pastes lives in this component's state until it is sent, and
// nowhere after: the daemon keeps the token it makes.
export function ClaudeLogin({
  core,
  waiting,
}: {
  core: Core;
  // A bot reports it waits for its model (WaitingForGateway).
  waiting: boolean;
}) {
  const [answer, setAnswer] = useState<LoginAnswer>();
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [code, setCode] = useState("");
  // Whether a sign-in ran from this step, so its end is shown.
  const [ran, setRan] = useState(false);
  // Why the daemon refused the latest start or code.
  const [refusal, setRefusal] = useState<string>();

  const read = useCallback(
    () =>
      core.login().then(
        (next) => {
          setAnswer(next);
          setFailure(undefined);
        },
        (error: unknown) => setFailure(message(error)),
      ),
    [core],
  );
  useEffect(() => {
    void read();
  }, [read, waiting]);

  const login =
    answer?.state === "read" ? (answer.login ?? undefined) : undefined;
  const session = login?.session ?? undefined;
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
          setRefusal(refused);
          void read();
        } else {
          setAnswer(next);
        }
        return next;
      })
      .catch((error: unknown) => {
        setFailure(message(error));
        return undefined;
      })
      .finally(() => setBusy(false));
  };
  const start = () =>
    void act(core.startLogin).then((next) => {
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

  if (answer === undefined || answer.state !== "read") {
    if (!waiting) return null;
    const why = answer && UNAVAILABLE[answer.state];
    if (!why && !failure) return null;
    return (
      <Step>
        <p className="text-sm text-muted-foreground">{why ?? failure}</p>
      </Step>
    );
  }
  const signedIn = login?.state === "loggedIn";
  if (signedIn && !running(session) && !ran && !waiting) return null;

  return (
    <Step>
      {login && <Status login={login} />}
      {session?.state === "waitingForCode" ? (
        <>
          <p className="text-sm">
            Sign in on the page that opened, then paste the code it shows.
          </p>
          <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-64 flex-1 flex-col gap-1 text-xs font-semibold">
              Code from Claude
              <Input
                value={code}
                onChange={(event) => setCode(event.target.value)}
                autoComplete="off"
                spellCheck={false}
                className="font-normal"
              />
            </label>
            <Button type="submit" disabled={busy || !code.trim()}>
              {busy ? "Checking…" : "Sign in"}
            </Button>
          </form>
          <div className="flex flex-wrap gap-2">
            {session.url && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => core.openLink(session.url!)}
              >
                Open the sign-in page again
              </Button>
            )}
            <Button variant="ghost" size="sm" onClick={cancel} disabled={busy}>
              Cancel
            </Button>
          </div>
        </>
      ) : running(session) ? (
        <Button variant="ghost" size="sm" onClick={cancel} disabled={busy}>
          Cancel
        </Button>
      ) : (
        !signedIn && (
          <Button className="self-start" onClick={start} disabled={busy}>
            {busy ? "Starting…" : "Sign in to Claude"}
          </Button>
        )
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
    </Step>
  );
}

function Step({ children }: { children: ReactNode }) {
  return (
    <section
      aria-label="Sign in to Claude for your bots"
      className="flex flex-col gap-2 rounded-xl border bg-card px-4 py-3"
    >
      <h2 className="text-sm font-semibold">Sign in to Claude for your bots</h2>
      <p className="text-xs text-muted-foreground">
        Bots on this PC use your Claude subscription. The sign-in stays with the
        garam bot service on this PC; the app never holds it.
      </p>
      {children}
    </section>
  );
}

// The words of the login and its latest sign-in, as the daemon answers.
function Status({ login }: { login: Login }) {
  const { session } = login;
  return (
    <p role="status" className="text-sm">
      {sessionWords(session ?? undefined) ?? loginWords(login)}
      {session?.message ? ` ${session.message}` : ""}
    </p>
  );
}

function sessionWords(session?: LoginSession): string | undefined {
  switch (session?.state) {
    case "starting":
      return "Starting the sign-in…";
    case "verifying":
      return "Checking the code with Claude…";
    case "failed":
      return "The sign-in failed. Start again.";
    case "cancelled":
      return "The sign-in was cancelled.";
    case "expired":
      return "The sign-in expired: no code came within 10 minutes.";
    default:
      return undefined;
  }
}

function loginWords({ state, account, message }: Login): string {
  switch (state) {
    case "loggedIn":
      return account ? `Signed in as ${account}.` : "Signed in.";
    case "missing":
      return "Not signed in.";
    case "expired":
      return "The sign-in expired.";
    default:
      return message
        ? `Couldn’t check the sign-in: ${message}`
        : "Couldn’t check the sign-in.";
  }
}
