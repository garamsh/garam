import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";

import type { Bot } from "./place";
import { age } from "./state";

// The one dialog of an action that asks first: the task in hand, the
// action's words and choices, and Cancel, which takes the first focus.
export function AskDialog({
  bot: {
    activity: { current },
  },
  now,
  title,
  action,
  working,
  failure,
  confirm,
  close,
  children,
}: {
  bot: Bot;
  now: number;
  title: string;
  action: string;
  // The action was confirmed and has not answered.
  working: boolean;
  failure?: string;
  confirm: () => void;
  close: () => void;
  children?: React.ReactNode;
}) {
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {title}
        </AlertDialogTitle>
        <AlertDialogDescription>
          {current
            ? "It is in the middle of a task right now."
            : "It reports no task right now."}
        </AlertDialogDescription>
        {current && (
          <div className="rounded-lg bg-muted px-3.5 py-3">
            <p className="text-xs text-muted-foreground">
              Doing now · {age(current.startedAt, now)}
            </p>
            <p className="text-sm font-semibold">{current.summary}</p>
          </div>
        )}
        {children}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>Cancel</AlertDialogCancel>
          <Button onClick={confirm} disabled={working}>
            {action}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
