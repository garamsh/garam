import type { ReactNode } from "react";

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "./frame";

// The box a way out stands in: leaving an organization, deleting one, or
// deleting an account.
export function ClosingSection({
  id,
  title,
  name,
  detail,
  action,
  actionLabel,
  act,
  more,
  failure,
}: {
  id?: string;
  title: string;
  // What is left or deleted.
  name: string;
  // What is lost.
  detail: string;
  action: string;
  // What the button is called to a screen reader, where its word alone
  // does not say what it leaves.
  actionLabel?: string;
  // Absent where it was done and only what `more` holds is left.
  act?: () => void;
  more?: ReactNode;
  failure?: string;
}) {
  return (
    <SettingsSection id={id} title={title}>
      {failure && <SettingsFailure>{failure}</SettingsFailure>}
      <SettingsGroup>
        <SettingsRow title={name} detail={detail} wrap>
          <div className="flex items-center gap-2">
            {act && (
              <SettingsButton
                className="text-danger"
                aria-label={actionLabel}
                onClick={act}
              >
                {action}
              </SettingsButton>
            )}
            {more}
          </div>
        </SettingsRow>
      </SettingsGroup>
    </SettingsSection>
  );
}

// What is asked before what cannot be taken back.
export function ConfirmDialog({
  title,
  description,
  confirm,
  pending = false,
  onConfirm,
  onClose,
}: {
  title: string;
  description: string;
  confirm: string;
  // The answer is on its way; the dialog stays.
  pending?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const { t } = useEnv();
  return (
    <AlertDialog open onOpenChange={(open) => !open && !pending && onClose()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {title}
        </AlertDialogTitle>
        <AlertDialogDescription>{description}</AlertDialogDescription>
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={pending}>
            {t("prefs.cancel")}
          </AlertDialogCancel>
          <Button variant="destructive" disabled={pending} onClick={onConfirm}>
            {confirm}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
