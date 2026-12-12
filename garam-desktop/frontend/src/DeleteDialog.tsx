import { useState } from "react";

import { AskDialog } from "./AskDialog";
import { useT } from "./i18n";
import { message } from "./message";
import type { Bot } from "./place";

// Asks before a bot is deleted, which waits for its task in hand.
export function DeleteDialog({
  bot,
  now,
  remove,
  close,
}: {
  bot: Bot;
  now: number;
  // Answers false where the daemon is too old to wait for the task.
  remove: () => Promise<boolean>;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    remove().then(
      (done) => {
        if (done) {
          close();
          return;
        }
        setFailure(t("delete.tooOld", { name: bot.name }));
        setWorking(false);
      },
      (error: unknown) => {
        setFailure(message(error, t));
        setWorking(false);
      },
    );
  };
  return (
    <AskDialog
      bot={bot}
      now={now}
      title={t("delete.title", { name: bot.name })}
      action={
        working ? t("delete.working") : t("delete.action", { name: bot.name })
      }
      working={working}
      failure={failure}
      confirm={confirm}
      close={close}
    >
      <p className="text-sm">{t("delete.body", { name: bot.name })}</p>
    </AskDialog>
  );
}
