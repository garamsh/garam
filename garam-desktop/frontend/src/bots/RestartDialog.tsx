import { useState } from "react";

import { AskDialog } from "./AskDialog";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Bot } from "../core/place";

export function RestartDialog({
  bot,
  now,
  restart,
  close,
}: {
  bot: Bot;
  now: number;
  restart: () => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    restart().then(close, (error: unknown) => {
      setFailure(message(error, t));
      setWorking(false);
    });
  };
  return (
    <AskDialog
      bot={bot}
      now={now}
      title={t("restart.title", { name: bot.name })}
      action={
        working ? t("restart.working") : t("restart.action", { name: bot.name })
      }
      working={working}
      failure={failure}
      confirm={confirm}
      close={close}
    >
      <p className="text-sm">
        {bot.activity.current ? t("restart.cutsOff") : t("restart.idle")}
      </p>
    </AskDialog>
  );
}
