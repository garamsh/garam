import { useState } from "react";

import { AskDialog } from "./AskDialog";
import type { Bot } from "./place";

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
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    restart().then(close, (error: unknown) => {
      setFailure(error instanceof Error ? error.message : String(error));
      setWorking(false);
    });
  };
  return (
    <AskDialog
      bot={bot}
      now={now}
      title={`Restart ${bot.name}?`}
      action={working ? "Restarting…" : `Restart ${bot.name}`}
      working={working}
      failure={failure}
      confirm={confirm}
      close={close}
    >
      <p className="text-sm">
        {bot.activity.current
          ? "Restarting cuts this task off. It starts over, and work not yet saved or posted is lost."
          : "It stops, then starts again after a few seconds."}
      </p>
    </AskDialog>
  );
}
