import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { NEW_ORGANIZATION } from "../core/account";
import { useT } from "../i18n";
import { KeyringNotice } from "../computer/KeyringNotice";
import { message } from "../lib/message";
import type { Overview } from "../core/organization";
import type { Core } from "../core/place";

// The page of a person with no organization, and of making another,
// which garam.sh does. The account's organizations are all listed
// without a step here (ADR-0434). Signed out, the one thing to do is
// sign in.
export function JoinOrg({
  core,
  overview,
  changed,
  signIn,
}: {
  core: Core;
  overview?: Overview;
  changed: () => void;
  signIn: () => void;
}) {
  const t = useT();
  const [failure, setFailure] = useState<string>();
  const onGaram = (path: string) =>
    core.web().then(
      (web) => core.openLink(web + path),
      (error) => setFailure(message(error, t)),
    );

  return (
    <section aria-label={t("shell.joinOrg")} className="flex flex-col gap-3">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="screen-title">{t("shell.joinOrg")}</h1>
        {overview?.signedIn && (
          <Button
            variant="outline"
            size="sm"
            className="ml-auto"
            onClick={() => void onGaram(NEW_ORGANIZATION)}
          >
            {t("join.createOnGaram")}
          </Button>
        )}
      </div>
      {overview?.keyringLocked && <KeyringNotice core={core} done={changed} />}
      {overview && !overview.signedIn && !overview.keyringLocked && (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted-foreground">
            {t("join.signInFirst")}
          </p>
          <Button onClick={signIn}>{t("profile.signIn")}</Button>
        </div>
      )}
      {overview?.signedIn && overview.unread && (
        <p role="alert" className="text-xs text-danger">
          {t("join.unread")}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
