import { useCallback, useEffect, useState } from "react";

import { sizeOf } from "@garam/design/cowork/files/size";
import { Button } from "@garam/design/ui/button";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core, LeftFolder } from "./place";

// What the PC keeps of bots deleted before, which a person moves to the
// trash one by one. Nothing is shown where nothing is left.
export function LeftFolders({
  core,
}: {
  core: Pick<Core, "leftFolders" | "removeLeftFolders">;
}) {
  const t = useT();
  const [left, setLeft] = useState<LeftFolder[]>([]);
  // The one being removed, and the one there is no trash for.
  const [working, setWorking] = useState<string>();
  const [noTrash, setNoTrash] = useState<string>();
  const [failure, setFailure] = useState<string>();
  const read = useCallback(
    () =>
      core.leftFolders().then(
        (found) => setLeft(found ?? []),
        (error: unknown) => {
          setFailure(message(error, t));
        },
      ),
    [core, t],
  );
  useEffect(() => void read(), [read]);
  const remove = (uid: string, permanent: boolean) => {
    setWorking(uid);
    setFailure(undefined);
    core
      .removeLeftFolders(uid, permanent)
      .then(
        async ({ trashUnavailable }) => {
          if (trashUnavailable) setNoTrash(uid);
          else await read();
        },
        (error: unknown) => setFailure(message(error, t)),
      )
      .finally(() => setWorking(undefined));
  };
  if (left.length === 0 && !failure) return null;
  return (
    <section
      aria-label={t("left.title")}
      className="flex flex-col gap-2 border-t pt-4"
    >
      <h2 className="text-lg font-semibold">{t("left.title")}</h2>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <ul className="flex flex-col divide-y">
        {left.map(({ bot, uid, bytes }) => (
          <li key={uid} className="flex flex-wrap items-center gap-3 py-2">
            <span className="min-w-0 flex-1 truncate text-sm font-medium">
              {bot}
            </span>
            <span className="text-xs text-muted-foreground">
              {sizeOf(bytes)}
            </span>
            {noTrash === uid ? (
              <>
                <span role="alert" className="text-xs text-danger">
                  {t("left.noTrash")}
                </span>
                <Button
                  variant="destructive"
                  disabled={working !== undefined}
                  onClick={() => remove(uid, true)}
                >
                  {t("delete.permanent")}
                </Button>
              </>
            ) : (
              <Button
                variant="outline"
                disabled={working !== undefined}
                onClick={() => remove(uid, false)}
              >
                {t("left.toTrash")}
              </Button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
