import { useState } from "react";

import { Button } from "@garam/design/ui/button";

import { AskDialog } from "./AskDialog";
import { useT } from "./i18n";
import { message } from "./message";
import type { Bot } from "./place";

// What a delete came to: done, or left because the daemon is too old or
// the PC has no trash for the bot's folders.
export type Removed = "done" | "tooOld" | "noTrash";

// Asks before a bot is deleted, which waits for its task in hand, and
// whether its chat goes with it, as it does unless unticked. Its folders
// go to the trash; where the PC has none, it asks again before they are
// removed for good.
export function DeleteDialog({
  bot,
  now,
  remove,
  openFolders,
  close,
}: {
  bot: Bot;
  now: number;
  remove: (withChat: boolean, permanent: boolean) => Promise<Removed>;
  openFolders: () => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [withChat, setWithChat] = useState(true);
  const [noTrash, setNoTrash] = useState(false);
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    remove(withChat, noTrash).then(
      (removed) => {
        if (removed === "done") {
          close();
          return;
        }
        if (removed === "noTrash") setNoTrash(true);
        else setFailure(t("delete.tooOld", { name: bot.name }));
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
        working
          ? t("delete.working")
          : t(noTrash ? "delete.permanent" : "delete.action")
      }
      destructive
      working={working}
      failure={failure}
      confirm={confirm}
      close={close}
    >
      {noTrash ? (
        <p role="alert" className="text-sm text-danger">
          {t("delete.noTrash")}
        </p>
      ) : (
        <>
          <div className="flex items-center justify-between gap-3">
            <p className="text-sm">{t("delete.body")}</p>
            <Button
              variant="outline"
              size="sm"
              className="shrink-0"
              disabled={working}
              onClick={() =>
                openFolders().catch((error: unknown) =>
                  setFailure(message(error, t)),
                )
              }
            >
              {t("delete.openFolder")}
            </Button>
          </div>
          <p className="text-sm text-danger">{t("delete.secrets")}</p>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={withChat}
              disabled={working}
              onChange={(event) => setWithChat(event.target.checked)}
            />
            {t("delete.withChat")}
          </label>
        </>
      )}
    </AskDialog>
  );
}
