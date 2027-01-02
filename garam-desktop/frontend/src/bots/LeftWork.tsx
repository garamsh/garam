import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import { sizeOf } from "../lib/size";

// Work a worker had not saved when its chat was deleted (ADR-0505).
export type LeftWorkItem = {
  id: string;
  worker: string;
  // Absent where its size is not known.
  bytes?: number;
  // When its worker was dismissed.
  since: string;
  // When it is removed if no repository in it holds work that is nowhere
  // else, absent where no file outside a repository was found.
  removes?: string;
  // No check of its folder has answered, so neither is known of it.
  unread: boolean;
};

// What is left of one worker, as it was just looked at. `unknown` says
// that not all of it could be looked at, and `checked` names what was
// seen, empty where nothing of it could be checked.
export type LeftWorkSeen = {
  bytes: number;
  unknown: boolean;
  // How many repositories in it are not known to be saved elsewhere.
  unsaved: number;
  checked: string;
};

// What the screen is given of it. `remove` is for good and takes what
// `look` answered; the items are read anew by whoever gives them.
export type LeftWorkPort = {
  items: LeftWorkItem[];
  look: (id: string) => Promise<LeftWorkSeen>;
  open: (id: string) => Promise<void>;
  remove: (id: string, checked: string) => Promise<void>;
};

// Anything left is something to lose, so less than a megabyte is said in
// kilobytes, never as none.
const leftSize = (bytes: number) =>
  bytes < 1e6
    ? `${Math.max(1, Math.floor(bytes / 1e3))}\u00a0KB`
    : sizeOf(bytes);

export function LeftWork({ items, look, open, remove }: LeftWorkPort) {
  const t = useT();
  const format = useFormat();
  const [asking, setAsking] = useState<LeftWorkItem & LeftWorkSeen>();
  const [working, setWorking] = useState(false);
  const [problem, setProblem] = useState<string>();

  const failed = (error: unknown) =>
    setProblem(t("leftWork.failed", { reason: message(error, t) }));

  // It is looked at before it is asked about, so that the size said and
  // what is deleted are what is there now.
  const ask = (item: LeftWorkItem) => {
    setProblem(undefined);
    setWorking(true);
    look(item.id)
      .then((seen) => {
        if (seen.checked) setAsking({ ...item, ...seen });
        else setProblem(t("leftWork.unread", { name: item.worker }));
      }, failed)
      .finally(() => setWorking(false));
  };

  const show = (item: LeftWorkItem) => {
    setProblem(undefined);
    open(item.id).catch((error) =>
      setProblem(t("leftWork.openFailed", { reason: message(error, t) })),
    );
  };

  // A date that has passed removed nothing, so it is not said again.
  const until = (item: LeftWorkItem) => {
    const day = { month: "short", day: "numeric" } as const;
    const left = t("leftWork.since", { date: format.date(item.since, day) });
    if (item.unread) return left;
    const removes =
      item.removes && new Date(item.removes).getTime() > Date.now()
        ? t("leftWork.removes", { date: format.date(item.removes, day) })
        : t("leftWork.stays");
    return `${left} · ${removes}`;
  };

  const confirm = (item: LeftWorkItem & LeftWorkSeen) => {
    setWorking(true);
    remove(item.id, item.checked)
      .catch(failed)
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
          <span className="ml-3.5 w-44" />
        </div>
        <ul aria-label={t("leftWork.title")}>
          {items.map((item) => (
            <li
              key={item.id}
              className="flex min-h-13.5 items-center gap-3 border-b px-3 text-name leading-5.5"
            >
              <span className="min-w-0 flex-1 py-2 break-words">
                {item.worker}
                <span className="block text-sm text-muted-foreground">
                  {until(item)}
                </span>
              </span>
              <span className="w-22.5 shrink-0 text-right text-sm text-muted-foreground">
                {item.bytes === undefined
                  ? t("leftWork.unknownSize")
                  : leftSize(item.bytes)}
              </span>
              <span className="ml-3.5 flex w-44 shrink-0 justify-end gap-2">
                <Button
                  variant="ghost"
                  size="sm"
                  className="px-2.5"
                  aria-label={t("leftWork.openNamed", { name: item.worker })}
                  onClick={() => show(item)}
                >
                  {t("leftWork.open")}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  className="px-2.5"
                  aria-label={t("leftWork.removeNamed", { name: item.worker })}
                  disabled={working}
                  onClick={() => ask(item)}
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
              {t(asking.unknown ? "leftWork.warnUnknown" : "leftWork.warn", {
                size: leftSize(asking.bytes),
              })}
              {asking.unsaved > 0 &&
                ` ${t("leftWork.warnRepositories", { count: asking.unsaved })}`}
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
