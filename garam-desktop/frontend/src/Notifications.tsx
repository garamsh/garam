import { Button } from "@garam/design/ui/button";
import { useEffect, useState } from "react";

import type { Notifications as Kinds } from "./account";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Core } from "./place";

const CHOICES: [keyof Kinds, Word, Word][] = [
  ["chats", "notifications.chats", "notifications.chatsHint"],
  ["faults", "notifications.faults", "notifications.faultsHint"],
];

// Which desktop notifications are raised. They are kept with the
// account, so the choice follows the person to any computer; with no
// account signed in, the screen offers the sign-in instead.
export function Notifications({
  core,
  signedIn = true,
  signIn,
}: {
  core: Pick<Core, "notifications" | "setNotification">;
  signedIn?: boolean;
  signIn?: () => void;
}) {
  const t = useT();
  const [kinds, setKinds] = useState<Kinds>();
  const [failure, setFailure] = useState<string>();
  // A change is on its way; another waits for its answer.
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (!signedIn) return;
    let current = true;
    core.notifications().then(
      (read) => current && setKinds(read),
      (error) =>
        current &&
        setFailure(
          t("notifications.readFailed", { reason: message(error, t) }),
        ),
    );
    return () => {
      current = false;
    };
  }, [core, t, signedIn]);
  const choose = (kind: keyof Kinds, on: boolean) => {
    if (!kinds || saving) return;
    setFailure(undefined);
    setSaving(true);
    // Only the kind that changed is sent, so what is changed elsewhere
    // meanwhile is not undone by what this screen last read.
    core.setNotification(kind, on).then(
      (kept) => {
        setKinds(kept);
        setSaving(false);
      },
      (error) => {
        setFailure(
          t("notifications.changeFailed", { reason: message(error, t) }),
        );
        setSaving(false);
      },
    );
  };
  return (
    <section
      aria-label={t("settings.notifications")}
      className="flex flex-col gap-4 pt-2"
    >
      <h1 className="text-2xl font-bold tracking-tight">
        {t("settings.notifications")}
      </h1>
      {!signedIn ? (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted-foreground">
            {t("notifications.signInFirst")}
          </p>
          {signIn && <Button onClick={signIn}>{t("profile.signIn")}</Button>}
        </div>
      ) : (
        <>
          <fieldset
            className="flex flex-col gap-3 text-sm"
            disabled={!kinds || saving}
          >
            <legend className="mb-1 text-sm font-semibold">
              {t("notifications.tellMe")}
            </legend>
            {CHOICES.map(([kind, label, hint]) => (
              <label key={kind} className="flex items-start gap-2">
                <input
                  type="checkbox"
                  checked={kinds?.[kind] ?? false}
                  onChange={(event) => choose(kind, event.target.checked)}
                  className="mt-0.5 accent-primary"
                />
                <span className="flex flex-col">
                  {t(label)}
                  <span className="text-xs text-muted-foreground">
                    {t(hint)}
                  </span>
                </span>
              </label>
            ))}
          </fieldset>
          <p className="text-xs text-muted-foreground">
            {t("notifications.kept")}
          </p>
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
        </>
      )}
    </section>
  );
}
