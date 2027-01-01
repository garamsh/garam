import { useCallback, useState } from "react";

import { sizeOf } from "@garam/design/cowork/files/size";
import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";

import { useDaemonRead } from "../lib/useDaemonRead";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Core, LeftFolder } from "../core/place";

// What the PC keeps of bots deleted before, which a person moves to the
// trash one by one. Nothing is shown where nothing is left.
export function LeftFolders({
  core,
  starts,
}: {
  core: Pick<Core, "leftFolders" | "leftFolderSize" | "removeLeftFolders">;
  // How many times the service was started from the screen: read anew
  // at each.
  starts?: number;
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
          for (const { uid, kept } of found ?? [])
            if (!kept)
              core.leftFolderSize(uid).then(
                (bytes) => setSizes((known) => ({ ...known, [uid]: bytes })),
                () => undefined,
              );
        },
        () => {
          setUnread(true);
          return false;
        },
      ),
    [core],
  );
  const readAsStarted = useCallback(() => read(), [read, starts]);
  useDaemonRead(readAsStarted);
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
  const deleted = left.filter((folder) => !folder.kept);
  const kept = left.filter((folder) => folder.kept);
  if (left.length === 0 && !failure && !unread) return null;
  return (
    <>
      {(deleted.length > 0 || failure || unread) && (
        <SettingsSection title={t("left.title")}>
          {unread && <SettingsFailure>{t("left.unread")}</SettingsFailure>}
          {deleted.length > 0 && (
            <p className="text-xs text-muted-foreground">
              {t("delete.secrets")}
            </p>
          )}
          {failure && <SettingsFailure>{failure}</SettingsFailure>}
          {deleted.length > 0 && (
            <SettingsGroup>
              {deleted.map((folder) => (
                <SettingsRow
                  key={folder.uid}
                  title={folder.bot}
                  detail={folder.uid in sizes && sizeOf(sizes[folder.uid])}
                >
                  <SettingsButton
                    disabled={working !== undefined}
                    onClick={() => remove(folder, false)}
                  >
                    {t("left.toTrash")}
                  </SettingsButton>
                </SettingsRow>
              ))}
            </SettingsGroup>
          )}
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
        </SettingsSection>
      )}
      {kept.length > 0 && (
        <SettingsSection title={t("left.keptTitle")}>
          <p className="text-xs text-muted-foreground">{t("left.keptNote")}</p>
          <SettingsGroup>
            {kept.map((folder) => (
              <SettingsRow key={folder.bot} title={folder.bot} />
            ))}
          </SettingsGroup>
        </SettingsSection>
      )}
    </>
  );
}
