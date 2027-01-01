import { useState } from "react";

import { Button } from "@garam/design/ui/button";

import { AskDialog } from "./AskDialog";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { message } from "../lib/message";
import { type Bot, DeleteStep } from "../core/place";

// A delete that failed once the bot had stopped: the step it failed in,
// and whether that was for something mounted in its folders.
export interface Failed {
  left: DeleteStep;
  mounted: boolean;
  withChat: boolean;
}

// What a delete came to: done, left because the daemon is too old or the
// PC has no trash for the bot's folders, or failed part way.
export type Removed = "done" | "tooOld" | "noTrash" | "mounted" | Failed;

// What a failed delete leaves, and what to do.
function failedWords({ left, mounted, withChat }: Failed): Word {
  if (left === DeleteStep.StepFolders)
    return mounted ? "delete.mounted" : "delete.foldersKept";
  if (left === DeleteStep.StepChat) return "delete.chatKept";
  if (left === DeleteStep.StepSecrets) return "delete.secretsKept";
  return withChat ? "delete.botKept" : "delete.botKeptArchived";
}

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
  // Absent where the folders are not this computer's to open.
  openFolders?: () => Promise<void>;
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
        else if (removed === "mounted") setFailure(t("left.mounted"));
        else if (removed === "tooOld")
          setFailure(t("delete.tooOld", { name: bot.name }));
        else setFailure(t(failedWords(removed)));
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
            {openFolders && (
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
            )}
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
