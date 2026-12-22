import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { NEW_ORGANIZATION } from "./account";
import { useT } from "./i18n";
import { KeyringNotice } from "./KeyringNotice";
import { message } from "./message";
import type { Overview } from "./organization";
import type { Core } from "./place";

// Joining an organization of the signed-in account, or making one,
// which garam.sh does. Signed out, the one thing to do is sign in.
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
  const [joining, setJoining] = useState<string>();
  const joinable = overview?.joinable ?? [];

  const join = (id: string) => {
    setJoining(id);
    core.joinOrganization(id).then(
      () => {
        setJoining(undefined);
        setFailure(undefined);
        changed();
      },
      (error) => {
        setJoining(undefined);
        setFailure(message(error, t));
      },
    );
  };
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
      {overview?.signedIn && joinable.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("join.none")}</p>
      )}
      {joinable.length > 0 && (
        <ul
          aria-label={t("join.list")}
          className="divide-y rounded-xl border bg-card"
        >
          {joinable.map(({ id, name }) => (
            <li key={id} className="flex items-center gap-3 px-4 py-3">
              <span className="text-sm font-semibold">{name}</span>
              <Button
                size="sm"
                className="ml-auto"
                disabled={joining !== undefined}
                onClick={() => join(id)}
              >
                {t("join.join")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
