import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { UnreadComments } from "../core/comments";
import type { CoworkSpace } from "../core/coworkCore";
import { useT } from "../i18n";
import { en, type Word } from "../messages.en";
import { codeOf, message } from "../lib/message";

// What of a page's comments could not be read, a line each, with the
// way out of the two cases that have one. Each way out asks first and
// says what stays and what changes.

type Way = "forgetShare" | "setAsideComments";

export function CommentRecovery({
  cowork,
  id,
  sharingFault,
  unread,
  done,
}: {
  cowork: CoworkSpace;
  id: string;
  // Why the page's sharing could not be read.
  sharingFault: unknown;
  unread?: UnreadComments;
  done: () => void;
}) {
  const t = useT();
  const [asked, setAsked] = useState<Way>();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const fault = codeOf(sharingFault)?.code;
  const account = ["cowork.other_account", "cowork.copy_missing"].includes(
    fault ?? "",
  );
  const forgettable =
    !!cowork.forgetShare &&
    [fault, unread?.copy?.code].includes("cowork.copy_missing");
  const damaged =
    !!cowork.setAsideComments &&
    unread?.own?.code === "cowork.comments_damaged";
  const reason = (left: { code?: string; account?: string }) => {
    const word = `error.${left.code}`;
    return left.code && word in en
      ? t(word as Word, { account: left.account ?? "" })
      : "";
  };
  const offer = (way: Way) => (
    <Button
      variant="outline"
      size="sm"
      onClick={() => {
        setFailure(undefined);
        setAsked(way);
      }}
    >
      {t(`cowork.${way}`)}
    </Button>
  );
  const confirm = (way: Way) => {
    setWorking(true);
    setFailure(undefined);
    cowork[way]!(id)
      .then(
        () => {
          setAsked(undefined);
          done();
        },
        (error: unknown) => setFailure(message(error, t)),
      )
      .finally(() => setWorking(false));
  };

  return (
    <>
      {account && (
        <p role="alert" className="px-6 pt-2 text-xs break-words text-danger">
          {message(sharingFault, t)}
        </p>
      )}
      {unread?.copy && (
        <p role="alert" className="px-6 pt-2 text-xs break-words text-danger">
          {t("cowork.copyUnread")} {!account && reason(unread.copy)}
        </p>
      )}
      {unread?.own && (
        <p role="alert" className="px-6 pt-2 text-xs break-words text-danger">
          {t("cowork.ownUnread")} {reason(unread.own)}
        </p>
      )}
      {(forgettable || damaged) && (
        <div className="flex gap-2 px-6 pt-2">
          {forgettable && offer("forgetShare")}
          {damaged && offer("setAsideComments")}
        </div>
      )}
      {asked && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsked(undefined)}
        >
          <AlertDialogContent className="gap-3">
            <AlertDialogTitle>{t(`cowork.${asked}`)}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(`cowork.${asked}Note`)}
            </AlertDialogDescription>
            {failure && (
              <p role="alert" className="text-xs break-words text-danger">
                {failure}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("cowork.cancel")}
              </AlertDialogCancel>
              <Button disabled={working} onClick={() => confirm(asked)}>
                {t(`cowork.${asked}`)}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </>
  );
}
