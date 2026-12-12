import { useEffect, useState } from "react";

import type { Notifications as Kinds } from "./account";
import { message } from "./message";
import type { Core } from "./place";

const CHOICES: [keyof Kinds, string, string][] = [
  ["chats", "Chats", "A bot writes to you or replies."],
  ["handOffs", "Hand-offs", "An item is handed to you."],
  ["faults", "Bot problems", "A bot stops responding or fails to start."],
];

// Which desktop notifications are raised. They are kept with the
// account, so the choice follows the person to any computer.
export function Notifications({
  core,
}: {
  core: Pick<Core, "notifications" | "setNotifications">;
}) {
  const [kinds, setKinds] = useState<Kinds>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.notifications().then(
      (read) => current && setKinds(read),
      (error) =>
        current &&
        setFailure(`Couldn’t read the notification settings: ${message(error)}`),
    );
    return () => {
      current = false;
    };
  }, [core]);
  const choose = (kind: keyof Kinds, on: boolean) => {
    if (!kinds) return;
    setFailure(undefined);
    core.setNotifications({ ...kinds, [kind]: on }).then(
      (kept) => setKinds(kept),
      (error) =>
        setFailure(`Couldn’t change the notifications: ${message(error)}`),
    );
  };
  return (
    <section aria-label="Notifications" className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">Notifications</h1>
      <fieldset className="flex flex-col gap-3 text-sm" disabled={!kinds}>
        <legend className="mb-1 text-sm font-semibold">Tell me when</legend>
        {CHOICES.map(([kind, label, hint]) => (
          <label key={kind} className="flex items-start gap-2">
            <input
              type="checkbox"
              checked={kinds?.[kind] ?? false}
              onChange={(event) => choose(kind, event.target.checked)}
              className="mt-0.5 accent-primary"
            />
            <span className="flex flex-col">
              {label}
              <span className="text-xs text-muted-foreground">{hint}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <p className="text-xs text-muted-foreground">
        Kept with your account, so it follows you to any computer.
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
