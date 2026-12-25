import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import type { Person } from "./account";
import { useT } from "./i18n";
import { RowsLoading } from "./Loading";
import { message } from "./message";

// Who is signed in, and the way out of it or in.
export function Profile({
  signedIn,
  person,
  signIn,
  signOut,
  disconnect,
  disconnected,
  rename,
  deleteAccount,
}: {
  // Absent until the core answers.
  signedIn?: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  signIn: () => void;
  signOut: () => void;
  // Ends this device's session, and empties its keychain.
  disconnect?: () => void;
  // This device was just disconnected: garam ended the session, or was
  // not reached.
  disconnected?: "revoked" | "unreached";
  // Changes the person's name.
  rename?: (name: string) => Promise<void>;
  // Opens garam.sh in the browser, where the account is deleted.
  deleteAccount?: () => Promise<void>;
}) {
  const t = useT();
  // The name while it is being changed.
  const [name, setName] = useState<string>();
  const [saving, setSaving] = useState(false);
  // Disconnecting waits for the person to say yes.
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [unopened, setUnopened] = useState<string>();
  const save = () => {
    if (!rename || name === undefined || saving || !name.trim()) return;
    setSaving(true);
    setFailure(undefined);
    rename(name).then(
      () => {
        setName(undefined);
        setSaving(false);
      },
      (error) => {
        setFailure(t("profile.renameFailed", { reason: message(error) }));
        setSaving(false);
      },
    );
  };
  if (signedIn === undefined) {
    return (
      <section
        aria-label={t("profile.title")}
        className="flex flex-col items-start gap-4 pt-2"
      >
        <h1 className="screen-title">{t("profile.title")}</h1>
        <RowsLoading rows={2} avatar={false} />
      </section>
    );
  }
  if (!signedIn) {
    return (
      <section
        aria-label={t("profile.title")}
        className="flex flex-col items-start gap-3 pt-2"
      >
        <h1 className="screen-title">{t("profile.title")}</h1>
        {disconnected && (
          <p role="status" className="text-sm text-muted-foreground">
            {t(
              disconnected === "revoked"
                ? "profile.disconnected"
                : "profile.disconnectedUnreached",
            )}
          </p>
        )}
        <Button onClick={signIn}>{t("profile.signIn")}</Button>
      </section>
    );
  }
  return (
    <section
      aria-label={t("profile.title")}
      className="flex flex-col items-start gap-4 pt-2"
    >
      <h1 className="screen-title">{t("profile.title")}</h1>
      <dl className="flex flex-col gap-3 text-sm">
        <div className="flex flex-col gap-0.5">
          <dt className="text-xs text-muted-foreground">{t("profile.name")}</dt>
          {name === undefined ? (
            <dd className="flex items-center gap-2 font-medium break-words">
              {person ? person.name : t("profile.nameUnreadable")}
              {person && rename && (
                <Button
                  variant="outline"
                  size="xs"
                  onClick={() => {
                    setFailure(undefined);
                    setName(person.name);
                  }}
                >
                  {t("profile.change")}
                </Button>
              )}
            </dd>
          ) : (
            <dd>
              <form
                className="flex items-center gap-2"
                onSubmit={(event) => {
                  event.preventDefault();
                  save();
                }}
              >
                <Input
                  autoFocus
                  aria-label={t("profile.name")}
                  value={name}
                  maxLength={100}
                  onChange={(event) => setName(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === "Escape") setName(undefined);
                  }}
                />
                <Button
                  type="submit"
                  size="sm"
                  disabled={saving || !name.trim()}
                >
                  {t("profile.save")}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setName(undefined)}
                >
                  {t("profile.cancel")}
                </Button>
              </form>
            </dd>
          )}
          {failure && (
            <dd role="alert" className="text-xs text-danger">
              {failure}
            </dd>
          )}
        </div>
        {person?.orgs?.length ? (
          <div className="flex flex-col gap-0.5">
            <dt className="text-xs text-muted-foreground">
              {t("profile.organizations")}
            </dt>
            <dd>{person.orgs.map((org) => org.name).join(", ")}</dd>
          </div>
        ) : null}
      </dl>
      <div className="flex gap-2">
        <Button variant="outline" onClick={signOut}>
          {t("profile.signOut")}
        </Button>
        {disconnect &&
          (asking ? (
            <>
              <span className="self-center text-sm">
                {t("profile.disconnectAsk")}
              </span>
              <Button
                variant="outline"
                onClick={() => {
                  setAsking(false);
                  disconnect();
                }}
              >
                {t("profile.disconnect")}
              </Button>
              <Button variant="ghost" onClick={() => setAsking(false)}>
                {t("profile.disconnectCancel")}
              </Button>
            </>
          ) : (
            <Button variant="outline" onClick={() => setAsking(true)}>
              {t("profile.disconnect")}
            </Button>
          ))}
      </div>
      {deleteAccount && (
        <Button
          variant="destructive"
          onClick={() => {
            setUnopened(undefined);
            deleteAccount().catch((error: unknown) =>
              setUnopened(message(error)),
            );
          }}
        >
          {t("profile.deleteAccount")}
        </Button>
      )}
      {unopened && (
        <p role="alert" className="text-xs text-danger">
          {unopened}
        </p>
      )}
    </section>
  );
}
