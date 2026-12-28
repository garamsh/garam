import { FileTextIcon } from "lucide-react";
import { useState } from "react";

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import type { Unshared } from "./model";

interface Asked {
  task: string;
  pages: readonly Unshared[];
}

/**
 * Asks whether to share too the pages a task links that its assignee
 * cannot read (ADR-0475 decision 14). The task is given either way.
 * Draw `question` once, somewhere that outlives the window that gave.
 */
export function useShare(share: (task: string, link: string) => Promise<void>) {
  const { t, why } = useEnv();
  const [asked, setAsked] = useState<Asked>();
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string>();

  const ask = (task: string, pages: readonly Unshared[]) => {
    if (pages.length === 0) return;
    setFailed(undefined);
    setAsked({ task, pages });
  };

  const press = async () => {
    if (!asked || sending) return;
    setSending(true);
    setFailed(undefined);
    let left = asked.pages;
    try {
      for (const page of asked.pages) {
        await share(asked.task, page.link);
        left = left.filter((one) => one !== page);
      }
      setAsked(undefined);
    } catch (error) {
      // Those shared are not asked about again.
      setAsked({ ...asked, pages: left });
      setFailed(why(error));
    } finally {
      setSending(false);
    }
  };

  const question = (
    <AlertDialog
      open={!!asked}
      onOpenChange={(open) => !open && setAsked(undefined)}
    >
      <AlertDialogContent aria-describedby={undefined}>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("taskPages.share.title")}</AlertDialogTitle>
        </AlertDialogHeader>
        <ul className="flex flex-col border-b">
          {asked?.pages.map((page) => (
            <li
              key={page.link}
              className="flex h-10 items-center gap-2 border-t text-sm"
            >
              <FileTextIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <span className="truncate">{page.title}</span>
            </li>
          ))}
        </ul>
        {failed && (
          <p role="alert" className="text-sm text-danger">
            {failed}
          </p>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel>{t("taskPages.share.no")}</AlertDialogCancel>
          <Button
            disabled={sending}
            aria-busy={sending}
            onClick={() => void press()}
          >
            {t("taskPages.share.yes")}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );

  return { ask, question };
}
