import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { CopyIcon } from "lucide-react";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";

// The secret as it is drawn: enough to tell it by, while the whole of it
// is what is copied.
const short = (secret: string) =>
  secret.length > 12 ? `${secret.slice(0, 4)}…${secret.slice(-4)}` : secret;

// The address a saved automation takes requests at, and what signs them
// (ADR-0428): the secret while this screen was just told it, and the way
// to put a new one in its place. With no address, the way to make one.
export function AutomationWebhook({
  address,
  secret,
  failure,
  make,
  replace,
}: {
  address: string;
  // Empty once it is no longer shown.
  secret: string;
  // What making the address failed with.
  failure?: string;
  make: () => Promise<unknown>;
  replace: (address: string) => Promise<unknown>;
}) {
  const t = useT();
  const [making, setMaking] = useState(false);
  const [asking, setAsking] = useState(false);
  const copy = (value: string) => void navigator.clipboard?.writeText(value);
  const copier = (label: string, value: string) => (
    <Button
      type="button"
      variant="outline"
      size="lg"
      aria-label={label}
      onClick={() => copy(value)}
    >
      <CopyIcon aria-hidden />
      {t("automations.copy")}
    </Button>
  );

  if (!address)
    return (
      <div className="flex flex-col items-start gap-2">
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <Button
          type="button"
          variant="outline"
          size="lg"
          disabled={making}
          onClick={() => {
            setMaking(true);
            void make().finally(() => setMaking(false));
          }}
        >
          {t("automations.addressMake")}
        </Button>
      </div>
    );
  return (
    <dl className="w-full max-w-205 divide-y">
      <div className="flex min-h-12 flex-wrap items-center gap-3">
        <dt className="w-16 shrink-0">{t("automations.address")}</dt>
        <dd className="min-w-0 flex-1 break-all">{address}</dd>
        {copier(t("automations.copyAddress"), address)}
      </div>
      <div className="flex min-h-12 flex-wrap items-center gap-3">
        <dt className="w-16 shrink-0">{t("automations.secret")}</dt>
        <dd className="min-w-0 flex-1">
          {secret && (
            <>
              <span>{short(secret)}</span>
              <span className="ml-3 text-xs text-muted-foreground">
                {t("automations.secretOnce")}
              </span>
            </>
          )}
        </dd>
        {secret ? (
          copier(t("automations.copySecret"), secret)
        ) : (
          <Button
            type="button"
            variant="outline"
            size="lg"
            onClick={() => setAsking(true)}
          >
            {t("automations.secretReplace")}
          </Button>
        )}
      </div>
      {asking && (
        <ReplaceDialog
          replace={() => replace(address)}
          close={() => setAsking(false)}
        />
      )}
    </dl>
  );
}

function ReplaceDialog({
  replace,
  close,
}: {
  replace: () => Promise<unknown>;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    replace().then(close, (error) => {
      setFailure(t("automations.secretFailed", { reason: message(error, t) }));
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {t("automations.secretReplace")}
        </AlertDialogTitle>
        <AlertDialogDescription>
          {t("automations.secretReplaceAsk")}
        </AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>
            {t("automations.cancel")}
          </AlertDialogCancel>
          <Button variant="destructive" onClick={confirm} disabled={working}>
            {t("automations.secretReplace")}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
