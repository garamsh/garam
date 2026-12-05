import { Button } from "@garam/design/ui/button";
import { useEffect, useRef, useState } from "react";

import type { SignInCode } from "./account";
import { message } from "./message";
import type { Core } from "./place";

type Step =
  | { step: "ask"; failure?: string }
  | { step: "starting" }
  | { step: "waiting"; code: SignInCode };

// The signed-out screen: it starts the device grant, shows the code,
// opens the page to approve it on and waits for the approval.
export function SignIn({
  core,
  done,
  back,
}: {
  core: Core;
  done: () => void;
  // Absent where this screen is all there is to show.
  back?: () => void;
}) {
  const [at, setAt] = useState<Step>({ step: "ask" });
  const wait = useRef<AbortController>(null);
  useEffect(() => () => wait.current?.abort(), []);

  const start = () => {
    wait.current?.abort();
    const current = new AbortController();
    wait.current = current;
    const live = () => !current.signal.aborted;
    setAt({ step: "starting" });
    core
      .startSignIn()
      .then(async (code) => {
        if (!live()) return;
        setAt({ step: "waiting", code });
        core.openLink(code.url);
        await core.finishSignIn(current.signal);
        if (live()) done();
      })
      .catch((error: unknown) => {
        if (live()) setAt({ step: "ask", failure: message(error) });
      });
  };
  const cancel = () => {
    wait.current?.abort();
    setAt({ step: "ask" });
  };

  if (at.step === "waiting") {
    return (
      <div className="flex flex-col items-start gap-3 pt-8">
        <h1 className="text-2xl font-bold tracking-tight">
          Approve the sign-in in your browser
        </h1>
        <p className="text-sm text-muted-foreground">
          Check that the page shows this code.
        </p>
        <p className="rounded-lg bg-muted px-4 py-3 font-mono text-2xl tracking-widest">
          {at.code.userCode}
        </p>
        <p role="status" className="text-xs text-muted-foreground">
          Waiting for your approval…
        </p>
        <div className="flex gap-2">
          <Button onClick={() => core.openLink(at.code.url)}>
            Open the page again
          </Button>
          <Button variant="outline" onClick={cancel}>
            Cancel
          </Button>
        </div>
      </div>
    );
  }
  return (
    <div className="flex flex-col items-start gap-3 pt-8">
      <h1 className="text-2xl font-bold tracking-tight">Sign in to garam</h1>
      <p className="text-sm text-muted-foreground">
        Then you can connect this PC and put bots on it. They run here and use
        its CPU and memory while it is on.
      </p>
      {at.step === "ask" && at.failure && (
        <p role="alert" className="text-sm text-danger">
          Couldn’t sign in: {at.failure}
        </p>
      )}
      <div className="flex gap-2">
        <Button onClick={start} disabled={at.step === "starting"}>
          {at.step === "starting" ? "Starting…" : "Sign in"}
        </Button>
        {back && (
          <Button variant="outline" onClick={back}>
            Not now
          </Button>
        )}
      </div>
    </div>
  );
}
