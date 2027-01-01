import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import { sizeOf } from "../lib/size";

// Work a worker had not saved when its chat was deleted (ADR-0505).
export type LeftWorkItem = { id: string; worker: string; bytes: number };

// What the screen is given of it. `remove` is for good, and the items
// are read anew by whoever gives them.
export type LeftWorkPort = {
  items: LeftWorkItem[];
  remove: (id: string) => Promise<void>;
};

// Anything left is something to lose, so less than a megabyte is said in
// kilobytes, never as none.
const leftSize = (bytes: number) =>
  bytes < 1e6
    ? `${Math.max(1, Math.floor(bytes / 1e3))}\u00a0KB`
    : sizeOf(bytes);

export function LeftWork({ items, remove }: LeftWorkPort) {
  const t = useT();
  const [asking, setAsking] = useState<LeftWorkItem>();
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState<string>();

  const confirm = (item: LeftWorkItem) => {
    setWorking(true);
    remove(item.id)
      .catch((error: unknown) =>
        setProblem(t("leftWork.failed", { reason: message(error, t) })),
      )
      .finally(() => {
        setWorking(false);
        setAsking(undefined);
      });
  };

  return (
    <div className="flex max-w-190 flex-col gap-3.5">
      <p className="text-sm text-muted-foreground">{t("leftWork.means")}</p>
      {problem && (
        <p role="alert" className="text-xs text-danger">
          {problem}
        </p>
      )}
      <div>
        <div
          aria-hidden
          className="flex h-9.5 items-center gap-3 border-b bg-muted px-3 text-sm font-title text-muted-foreground"
        >
          <span>{t("leftWork.worker")}</span>
          <span className="ml-auto w-22.5 text-right">
            {t("leftWork.size")}
          </span>
          <span className="ml-3.5 w-18" />
        </div>
        <ul aria-label={t("leftWork.title")}>
          {items.map((item) => (
            <li
              key={item.id}
              className="flex min-h-13.5 items-center gap-3 border-b px-3 text-name leading-5.5"
            >
              <span className="min-w-0 flex-1 break-words">{item.worker}</span>
              <span className="w-22.5 shrink-0 text-right text-sm text-muted-foreground">
                {leftSize(item.bytes)}
              </span>
              <span className="ml-3.5 shrink-0">
                <Button
                  variant="outline"
                  size="sm"
                  className="px-2.5"
                  aria-label={t("leftWork.removeNamed", { name: item.worker })}
                  disabled={working}
                  onClick={() => {
                    setProblem(undefined);
                    setAsking(item);
                  }}
                >
                  {t("leftWork.remove")}
                </Button>
              </span>
            </li>
          ))}
        </ul>
      </div>
      {asking && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsking(undefined)}
        >
          <AlertDialogContent className="gap-2 p-6 data-[size=default]:max-w-105 data-[size=default]:sm:max-w-105">
            <AlertDialogTitle className="text-lg leading-6.25 font-title">
              {t("leftWork.ask", { name: asking.worker })}
            </AlertDialogTitle>
            <AlertDialogDescription className="text-name leading-5.75 break-keep">
              {t("leftWork.warn", { size: leftSize(asking.bytes) })}
            </AlertDialogDescription>
            <div className="mt-3.5 flex justify-end gap-2">
              <AlertDialogCancel
                className="h-9 px-4 font-choice!"
                disabled={working}
              >
                {t("ask.cancel")}
              </AlertDialogCancel>
              <Button
                className="h-9 bg-danger px-4 font-choice text-background hover:bg-danger/90"
                disabled={working}
                onClick={() => confirm(asking)}
              >
                {t("leftWork.remove")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </div>
  );
}
