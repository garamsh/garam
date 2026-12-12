import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { NEW_ORGANIZATION } from "./account";
import { useT } from "./i18n";
import { message } from "./message";
import type { Overview } from "./organization";
import type { Core } from "./place";

// Joining an organization of the signed-in account, or making one,
// which garam.sh does.
export function JoinOrg({
  core,
  overview,
  changed,
}: {
  core: Core;
  overview?: Overview;
  changed: () => void;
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
        setFailure(message(error));
      },
    );
  };
  const onGaram = (path: string) =>
    core.web().then(
      (web) => core.openLink(web + path),
      (error) => setFailure(message(error)),
    );

  return (
    <section aria-label={t("join.title")} className="flex flex-col gap-3">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">{t("join.title")}</h1>
        <Button
          variant="outline"
          size="sm"
          className="ml-auto"
          onClick={() =>
            void onGaram(overview?.signedIn ? NEW_ORGANIZATION : "")
          }
        >
          {overview?.signedIn
            ? t("join.createOnGaram")
            : t("join.createAccount")}
        </Button>
      </div>
      {overview && !overview.signedIn && (
        <p className="text-sm text-muted-foreground">{t("join.signInFirst")}</p>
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
