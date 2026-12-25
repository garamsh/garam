import { useCallback, useEffect, useState } from "react";

import { sizeOf } from "@garam/design/cowork/files/size";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core, LeftFolder } from "./place";

// What the PC keeps of bots deleted before, which a person moves to the
// trash one by one. Nothing is shown where nothing is left.
export function LeftFolders({
  core,
}: {
  core: Pick<Core, "leftFolders" | "leftFolderSize" | "removeLeftFolders">;
}) {
  const t = useT();
  const [left, setLeft] = useState<LeftFolder[]>([]);
  const [sizes, setSizes] = useState<Record<string, number>>({});
  const [unread, setUnread] = useState(false);
  // The one being removed, and the one there is no trash for, which is
  // asked about before it is removed for good.
  const [working, setWorking] = useState<string>();
  const [asking, setAsking] = useState<LeftFolder>();
  const [failure, setFailure] = useState<string>();
  const read = useCallback(
    () =>
      core.leftFolders().then(
        (found) => {
          setLeft(found ?? []);
          setUnread(false);
          // Each is measured apart, so that no name waits for a size; one
          // that cannot be measured shows none.
          for (const { uid } of found ?? [])
            core.leftFolderSize(uid).then(
              (bytes) => setSizes((known) => ({ ...known, [uid]: bytes })),
              () => undefined,
            );
        },
        () => setUnread(true),
      ),
    [core],
  );
  useEffect(() => void read(), [read]);
  const remove = (folder: LeftFolder, permanent: boolean) => {
    const { uid } = folder;
    setWorking(uid);
    setFailure(undefined);
    core
      .removeLeftFolders(uid, permanent)
      .then(
        async ({ trashUnavailable, mounted }) => {
          setAsking(trashUnavailable ? folder : undefined);
          if (mounted) setFailure(t("left.mounted"));
          if (!trashUnavailable) await read();
        },
        (error: unknown) => {
          setAsking(undefined);
          setFailure(message(error, t));
        },
      )
      .finally(() => setWorking(undefined));
  };
  if (left.length === 0 && !failure && !unread) return null;
  return (
    <section
      aria-label={t("left.title")}
      className="flex flex-col gap-2 border-t pt-4"
    >
      <h2 className="text-lg font-semibold">{t("left.title")}</h2>
      {unread && (
        <p role="alert" className="text-xs text-danger">
          {t("left.unread")}
        </p>
      )}
      {left.length > 0 && (
        <p className="text-xs text-muted-foreground">{t("delete.secrets")}</p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <ul className="flex flex-col divide-y">
        {left.map((folder) => (
          <li
            key={folder.uid}
            className="flex flex-wrap items-center gap-3 py-2"
          >
            <span className="min-w-0 flex-1 truncate text-sm font-medium">
              {folder.bot}
            </span>
            <span className="text-xs text-muted-foreground">
              {folder.uid in sizes && sizeOf(sizes[folder.uid])}
            </span>
            <Button
              variant="outline"
              disabled={working !== undefined}
              onClick={() => remove(folder, false)}
            >
              {t("left.toTrash")}
            </Button>
          </li>
        ))}
      </ul>
      {asking && (
        <AlertDialog
          open
          onOpenChange={(open) =>
            !open && working === undefined && setAsking(undefined)
          }
        >
          <AlertDialogContent className="gap-3 p-6">
            <AlertDialogTitle className="text-xl font-bold">
              {t("left.askPermanent", { name: asking.bot })}
            </AlertDialogTitle>
            <AlertDialogDescription className="text-danger">
              {t("left.noTrash")}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working !== undefined}>
                {t("ask.cancel")}
              </AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={working !== undefined}
                onClick={() => remove(asking, true)}
              >
                {t("delete.permanent")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}
