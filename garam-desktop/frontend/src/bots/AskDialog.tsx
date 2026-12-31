import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";

import { useT } from "../i18n";
import type { Bot } from "../core/place";
import { age, taskName } from "./state";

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
  destructive = false,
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
  // The action removes what cannot be had again.
  destructive?: boolean;
  confirm: () => void;
  close: () => void;
  children?: React.ReactNode;
}) {
  const t = useT();
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {title}
        </AlertDialogTitle>
        <AlertDialogDescription>
          {current ? t("ask.busy") : t("ask.idle")}
        </AlertDialogDescription>
        {current && (
          <div className="rounded-lg bg-muted px-3.5 py-3">
            <p className="text-xs text-muted-foreground">
              {t("ask.doing", { age: age(current.startedAt, now, t) })}
            </p>
            <p className="text-sm font-semibold">
              {taskName(current.summary, t)}
            </p>
          </div>
        )}
        {children}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>
            {t("ask.cancel")}
          </AlertDialogCancel>
          <Button
            variant={destructive ? "destructive" : "default"}
            onClick={confirm}
            disabled={working}
          >
            {action}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
