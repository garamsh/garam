import { Button } from "@garam/design/ui/button";
import { useEffect, useRef, useState } from "react";

import type { SignInPage } from "../core/account";
import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import { CopyAddress } from "./CopyAddress";

type Step =
  | { step: "ask"; failure?: string }
  | { step: "starting" }
  | { step: "waiting"; page: SignInPage };

// The signed-out screen: it starts the sign-in, opens garam's sign-in
// page in the system browser and waits for the browser to come back.
export function SignIn({
  core,
  done,
  back,
  ended,
}: {
  core: Core;
  // garam ended the sign-in there was.
  ended?: boolean;
  done: () => void;
  // Absent where this screen is all there is to show.
  back?: () => void;
}) {
  const t = useT();
  const botsHere = useBotsHere();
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
      .then(async (page) => {
        if (!live()) return;
        setAt({ step: "waiting", page });
        core.openLink(page.url);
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
        <h1 className="screen-title">{t("signIn.continueTitle")}</h1>
        <p className="text-sm text-muted-foreground">{t("signIn.inBrowser")}</p>
        <p role="status" className="text-xs text-muted-foreground">
          {t("signIn.waiting")}
        </p>
        <div className="flex gap-2">
          <Button onClick={() => core.openLink(at.page.url)}>
            {t("signIn.openAgain")}
          </Button>
          <CopyAddress url={at.page.url} />
          <Button variant="outline" onClick={cancel}>
            {t("signIn.cancel")}
          </Button>
        </div>
      </div>
    );
  }
  return (
    <div className="flex flex-col items-start gap-3 pt-8">
      <h1 className="screen-title">{t("signIn.title")}</h1>
      <p className="text-sm text-muted-foreground">
        {t(
          ended ? "signIn.ended" : botsHere ? "signIn.why" : "signIn.whyNoBots",
        )}
      </p>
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
