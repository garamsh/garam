import { NotificationSettings } from "@garam/design/settings/notifications";
import { useHeldRead } from "@garam/design/hooks/use-held";
import { useEffect, useRef, useState } from "react";

import type { Notifications as Kinds } from "../core/account";
import { useT } from "../i18n";
import { InSettings } from "./InSettings";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";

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
  // What was read before is drawn while it is read again.
  const [kept, hold, drop] = useHeldRead<Kinds>({
    org: "",
    screen: "notifications",
  });
  const [read, setKinds] = useState<Kinds>();
  const kinds = read ?? kept;
  // A change made meanwhile is newer than what a read under way
  // answers.
  const changes = useRef(0);
  const [failure, setFailure] = useState<string>();
  // A change is on its way; another waits for its answer.
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (!signedIn) return;
    let current = true;
    const before = changes.current;
    core.notifications().then(
      (answer) => {
        if (!current || changes.current !== before) return;
        setKinds(answer);
        hold(answer);
      },
      (error) => {
        if (!current) return;
        drop();
        setFailure(
          t("notifications.readFailed", { reason: message(error, t) }),
        );
      },
    );
    return () => {
      current = false;
    };
  }, [core, t, signedIn, hold, drop]);
  const choose = (kind: keyof Kinds, on: boolean) => {
    if (!kinds || saving) return;
    setFailure(undefined);
    setSaving(true);
    // Only the kind that changed is sent, so what is changed elsewhere
    // meanwhile is not undone by what this screen last read.
    core.setNotification(kind, on).then(
      (answer) => {
        changes.current += 1;
        setKinds(answer);
        hold(answer);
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
    <InSettings>
      <NotificationSettings
        kinds={CHOICES.map(([id, label, hint]) => ({
          id,
          label: t(label),
          hint: t(hint),
          on: kinds?.[id],
        }))}
        busy={saving}
        choose={(id, on) => choose(id as keyof Kinds, on)}
        failure={failure}
        signIn={signedIn ? undefined : signIn}
      />
    </InSettings>
  );
}
