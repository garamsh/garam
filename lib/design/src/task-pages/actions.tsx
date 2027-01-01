import { EllipsisIcon } from "lucide-react";
import { useRef, useState } from "react";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { useEnv } from "./env";
import type { MoveKind, TaskSummary } from "./model";

const MOVES = ["take", "return", "finish", "reopen"] as const;

// The ⋯ of one task: the moves garam lets the reader make, and deleting,
// which is asked about first since there is no way back. Nothing is
// drawn for a task with neither.
export function TaskMenu({
  task,
  without = [],
  move,
  remove,
  edit,
  takeBack,
}: {
  task: TaskSummary;
  // Moves that stand as buttons of their own.
  without?: readonly MoveKind[];
  move: (to: MoveKind) => void;
  remove: () => void;
  // Rewrites its title and words, where the reader may.
  edit?: () => void;
  // Takes it back from the reader's bot, which ends what the bot does.
  takeBack?: () => void;
}) {
  const { t } = useEnv();
  const [asking, setAsking] = useState(false);
  // The boxes open once the menu is gone: opened as the item is picked,
  // which takes the item away, WebKit leaves the menu standing.
  const rewrite = useRef(false);
  const moves = MOVES.filter(
    (kind) => task.moves.includes(kind) && !without.includes(kind),
  );
  if (moves.length === 0 && !task.deletes && !edit && !takeBack) return null;
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            data-more
            variant="ghost"
            size="icon-sm"
            className="text-muted-foreground"
            aria-label={t("taskPages.more")}
          >
            <EllipsisIcon aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="end"
          onCloseAutoFocus={(event) => {
            if (!rewrite.current) return;
            rewrite.current = false;
            event.preventDefault();
            edit?.();
          }}
        >
          {edit && (
            <DropdownMenuItem onSelect={() => (rewrite.current = true)}>
              {t("taskPages.edit")}
            </DropdownMenuItem>
          )}
          {takeBack && (
            <DropdownMenuItem onSelect={takeBack}>
              {t("taskPages.takeBack")}
            </DropdownMenuItem>
          )}
          {moves.map((kind) => (
            <DropdownMenuItem key={kind} onSelect={() => move(kind)}>
              {t(`taskPages.move.${kind}`)}
            </DropdownMenuItem>
          ))}
          {task.deletes && (
            <DropdownMenuItem
              variant="destructive"
              onSelect={() => setAsking(true)}
            >
              {t("taskPages.delete")}
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <AlertDialog open={asking} onOpenChange={setAsking}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("taskPages.delete.ask")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("taskPages.delete.about")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("taskPages.cancel")}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={remove}>
              {t("taskPages.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
