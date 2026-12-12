import { Button } from "@garam/design/ui/button";
import { useEffect, useRef, useState } from "react";

import type { SignInCode } from "./account";
import { useT } from "./i18n";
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
  const t = useT();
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
        if (live()) setAt({ step: "ask", failure: message(error, t) });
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
          {t("signIn.approveTitle")}
        </h1>
        <p className="text-sm text-muted-foreground">{t("signIn.checkCode")}</p>
        <p className="rounded-lg bg-muted px-4 py-3 font-mono text-2xl tracking-widest">
          {at.code.userCode}
        </p>
        <p role="status" className="text-xs text-muted-foreground">
          {t("signIn.waiting")}
        </p>
        <div className="flex gap-2">
          <Button onClick={() => core.openLink(at.code.url)}>
            {t("signIn.openAgain")}
          </Button>
          <Button variant="outline" onClick={cancel}>
            {t("signIn.cancel")}
          </Button>
        </div>
      </div>
    );
  }
  return (
    <div className="flex flex-col items-start gap-3 pt-8">
      <h1 className="text-2xl font-bold tracking-tight">{t("signIn.title")}</h1>
      <p className="text-sm text-muted-foreground">{t("signIn.why")}</p>
      {at.step === "ask" && at.failure && (
        <p role="alert" className="text-sm text-danger">
          {t("signIn.failed", { reason: at.failure })}
        </p>
      )}
      <div className="flex gap-2">
        <Button onClick={start} disabled={at.step === "starting"}>
          {at.step === "starting" ? t("signIn.starting") : t("signIn.signIn")}
        </Button>
        {back && (
          <Button variant="outline" onClick={back}>
            {t("signIn.notNow")}
          </Button>
        )}
      </div>
    </div>
  );
}
